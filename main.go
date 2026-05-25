package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	_ "modernc.org/sqlite"
)

type Tent struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Price       float64 `json:"price"`
	Image       string  `json:"image"`
	IsRented    bool    `json:"is_rented"`
}

type Order struct {
	ID           int
	TentName     string
	CustomerName string
	Phone        string
	DeliveryCity string
}

var db *sql.DB
var clients = make(map[*websocket.Conn]bool)
var broadcastCh = make(chan Tent)
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

const AdminUsername = "admin"
const AdminPassword = "BaseCampPassword2026"

// Сессияны тексеру функциясы
func checkAuth(r *http.Request) bool {
	cookie, err := r.Cookie("admin_session")
	if err != nil || cookie.Value != "authenticated" {
		return false
	}
	return true
}

func main() {
	var err error
	db, err = sql.Open("sqlite", "./tents_rent.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	initDatabase()
	go handleMessages()

	// 🔐 БАСТЫ БЕТТІ ҚОРҒАУ: Кірмеген болса, логин бетіне жібереді
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			if !checkAuth(r) {
				http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
				return
			}
			// Логиннен өткен болса, басты HTML файлын береді
			http.ServeFile(w, r, "./public/index.html")
			return
		}
		// Басқа статикалық файлдар (JS, CSS) үшін:
		http.FileServer(http.Dir("./public")).ServeHTTP(w, r)
	})

	http.HandleFunc("/api/tents", func(w http.ResponseWriter, r *http.Request) {
		if !checkAuth(r) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		handleGetTents(w, r)
	})

	http.HandleFunc("/api/rent", handleRentTent)
	http.HandleFunc("/ws", handleWebSocket)

	// Аутентификация
	http.HandleFunc("/admin/login", handleAdminLogin)
	http.HandleFunc("/admin/register", handleAdminRegister)
	http.HandleFunc("/admin", handleAdminPanel)
	http.HandleFunc("/admin/logout", handleAdminLogout) // Шығу батырмасы

	log.Println("Server starting on http://0.0.0.0:8081 ...")
	if err := http.ListenAndServe("0.0.0.0:8081", nil); err != nil {
		log.Fatal(err)
	}
}

func initDatabase() {
	db.Exec(`CREATE TABLE IF NOT EXISTS tents (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        name TEXT,
        description TEXT,
        price REAL,
        image TEXT,
        is_rented INTEGER DEFAULT 0
    );`)

	db.Exec(`CREATE TABLE IF NOT EXISTS orders (
        id INTEGER PRIMARY KEY AUTOINCREMENT,
        tent_id INTEGER,
        customer_name TEXT,
        phone TEXT,
        delivery_city TEXT,
        FOREIGN KEY(tent_id) REFERENCES tents(id)
    );`)

	db.Exec(`CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT UNIQUE,
		password TEXT
	);`)

	var count int
	db.QueryRow("SELECT COUNT(*) FROM tents").Scan(&count)
	if count == 0 {
		db.Exec(`INSERT INTO tents (name, description, price, image) VALUES 
            ('Caspian Dome', 'Ақтаудың теңіз жағалауындағы желге төзімді 2 кісілік шатыр.', 15.00, 'https://images.unsplash.com/photo-1504280390367-361c6d9f38f4?w=500'),
            ('Boztura Fortress', 'Шерқала мен Бозжыра алқабына арналған кең 6 кісілік шатыр.', 35.00, 'https://images.unsplash.com/photo-1510312305653-8ed496efae75?w=500'),
            ('Torysh Backpacker', 'Шар алқабына (Торыш) жаяу саяхатқа шығуға арналған жеңіл шатыр.', 20.00, 'https://images.unsplash.com/photo-1537905569824-f89f14cceb68?w=500')`)
	}
}

func handleGetTents(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query("SELECT id, name, description, price, image, is_rented FROM tents")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var tents []Tent
	for rows.Next() {
		var t Tent
		var isRentedInt int
		rows.Scan(&t.ID, &t.Name, &t.Description, &t.Price, &t.Image, &isRentedInt)
		t.IsRented = isRentedInt == 1
		tents = append(tents, t)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tents)
}

func handleRentTent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		Phone string `json:"phone"`
		City  string `json:"city"`
	}
	json.NewDecoder(r.Body).Decode(&req)

	db.Exec("INSERT INTO orders (tent_id, customer_name, phone, delivery_city) VALUES (?, ?, ?, ?)", req.ID, req.Name, req.Phone, req.City)
	db.Exec("UPDATE tents SET is_rented = 1 WHERE id = ?", req.ID)

	var t Tent
	var isRentedInt int
	db.QueryRow("SELECT id, name, description, price, image, is_rented FROM tents WHERE id = ?", req.ID).Scan(&t.ID, &t.Name, &t.Description, &t.Price, &t.Image, &isRentedInt)
	t.IsRented = isRentedInt == 1

	broadcastCh <- t
	w.WriteHeader(http.StatusOK)
}

// 🔑 LOGIN БЕТІ
func handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `
		<!DOCTYPE html>
		<html>
		<head>
			<title>Login - BaseCamp</title>
			<style>
				body { background: linear-gradient(135deg, #0f172a 0%, #1e1b4b 100%); color: #fff; font-family: sans-serif; display: flex; justify-content: center; align-items: center; height: 100vh; margin: 0; }
				.box { background: rgba(255,255,255,0.03); border: 1px solid rgba(255,255,255,0.08); padding: 2.5rem; border-radius: 16px; width: 320px; text-align: center; backdrop-filter: blur(10px); box-shadow: 0 20px 25px -5px rgba(0,0,0,0.3); }
				input { width: 100%; padding: 0.8rem; margin: 0.6rem 0; background: rgba(255,255,255,0.05); border: 1px solid rgba(255,255,255,0.1); border-radius: 8px; color: #fff; box-sizing: border-box; font-size: 1rem;}
				input:focus { border-color: #f59e0b; outline: none; }
				button { width: 100%; padding: 0.8rem; background: #f59e0b; border: none; border-radius: 8px; color: #000; font-weight: bold; cursor: pointer; margin-top: 1rem; font-size: 1rem;}
				button:hover { background: #d97706; }
				a { color: #f59e0b; text-decoration: none; font-size: 0.9rem; display: inline-block; margin-top: 1.5rem; }
			</style>
		</head>
		<body>
			<div class="box">
				<h2 style="color: #f59e0b; margin-top:0;">BaseCamp Кіру</h2>
				<form method="POST" action="/admin/login">
					<input type="text" name="username" placeholder="Қолданушы аты (Username)" required>
					<input type="password" name="password" placeholder="Құпия сөз (Password)" required>
					<button type="submit">Жүйеге кіру</button>
				</form>
				<a href="/admin/register">Жаңа аккаунт ашу (Тіркелу)</a>
			</div>
		</body>
		</html>`)
		return
	}

	if r.Method == http.MethodPost {
		username := r.FormValue("username")
		password := r.FormValue("password")

		if username == AdminUsername && password == AdminPassword {
			setSessionCookie(w)
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}

		var dbPassword string
		err := db.QueryRow("SELECT password FROM users WHERE username = ?", username).Scan(&dbPassword)
		if err == nil && dbPassword == password {
			setSessionCookie(w)
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<script>alert('Қате логин немесе пароль!'); window.location='/admin/login';</script>")
	}
}

// 📝 REGISTER БЕТІ
func handleAdminRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `
		<!DOCTYPE html>
		<html>
		<head>
			<title>Register - BaseCamp</title>
			<style>
				body { background: linear-gradient(135deg, #0f172a 0%, #1e1b4b 100%); color: #fff; font-family: sans-serif; display: flex; justify-content: center; align-items: center; height: 100vh; margin: 0; }
				.box { background: rgba(255,255,255,0.03); border: 1px solid rgba(255,255,255,0.08); padding: 2.5rem; border-radius: 16px; width: 320px; text-align: center; backdrop-filter: blur(10px); }
				input { width: 100%; padding: 0.8rem; margin: 0.6rem 0; background: rgba(255,255,255,0.05); border: 1px solid rgba(255,255,255,0.1); border-radius: 8px; color: #fff; box-sizing: border-box; font-size: 1rem;}
				input:focus { border-color: #10b981; outline: none; }
				button { width: 100%; padding: 0.8rem; background: #10b981; border: none; border-radius: 8px; color: #fff; font-weight: bold; cursor: pointer; margin-top: 1rem; font-size: 1rem;}
				button:hover { background: #059669; }
				a { color: #10b981; text-decoration: none; font-size: 0.9rem; display: inline-block; margin-top: 1.5rem; }
			</style>
		</head>
		<body>
			<div class="box">
				<h2 style="color: #10b981; margin-top:0;">Тіркелу Panel</h2>
				<form method="POST" action="/admin/register">
					<input type="text" name="username" placeholder="Логин ойлап табыңыз" required>
					<input type="password" name="password" placeholder="Пароль ойлап табыңыз" required>
					<button type="submit">Тіркелуді аяқтау</button>
				</form>
				<a href="/admin/login">Аккаунт бар ма? Кіру</a>
			</div>
		</body>
		</html>`)
		return
	}

	if r.Method == http.MethodPost {
		username := r.FormValue("username")
		password := r.FormValue("password")

		_, err := db.Exec("INSERT INTO users (username, password) VALUES (?, ?)", username, password)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err != nil {
			fmt.Fprint(w, "<script>alert('Бұл қолданушы аты бос емес!'); window.location='/admin/register';</script>")
			return
		}

		fmt.Fprint(w, "<script>alert('Тіркелу сәтті өтті! Енді кіріңіз.'); window.location='/admin/login';</script>")
	}
}

func setSessionCookie(w http.ResponseWriter) {
	cookie := &http.Cookie{
		Name:  "admin_session",
		Value: "authenticated",
		Path:  "/",
	}
	http.SetCookie(w, cookie)
}

func handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	cookie := &http.Cookie{
		Name:   "admin_session",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	}
	http.SetCookie(w, cookie)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

func handleAdminPanel(w http.ResponseWriter, r *http.Request) {
	if !checkAuth(r) {
		http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
		return
	}

	rows, err := db.Query(`
		SELECT o.id, t.name, o.customer_name, o.phone, o.delivery_city 
		FROM orders o 
		JOIN tents t ON o.tent_id = t.id
		ORDER BY o.id DESC`)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var orders []Order
	for rows.Next() {
		var o Order
		rows.Scan(&o.ID, &o.TentName, &o.CustomerName, &o.Phone, &o.DeliveryCity)
		orders = append(orders, o)
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `
	<!DOCTYPE html>
	<html>
	<head>
		<title>Admin Panel</title>
		<style>
			body { background: linear-gradient(135deg, #0f172a 0%, #1e1b4b 100%); color: #f8fafc; font-family: sans-serif; padding: 2rem; }
			.container { max-width: 1000px; margin: 0 auto; }
			h1 { color: #f59e0b; }
			table { width: 100%; border-collapse: collapse; background: rgba(255,255,255,0.03); border: 1px solid rgba(255,255,255,0.08); border-radius: 8px; }
			th, td { padding: 1rem; text-align: left; border-bottom: 1px solid rgba(255,255,255,0.08); }
			th { background: rgba(245, 158, 11, 0.1); color: #f59e0b; }
			.badge { background: #f59e0b; color: #000; padding: 0.25rem 0.5rem; border-radius: 4px; font-weight: bold;}
			.logout { float: right; color: #ef4444; border: 1px solid #ef4444; padding: 0.5rem 1rem; border-radius: 8px; text-decoration: none;}
		</style>
	</head>
	<body>
		<div class="container">
			<a href="/admin/logout" class="logout">Logout</a>
			<h1>📊 BaseCamp Live Orders Panel</h1>
			<table>
				<thead>
					<tr><th>ID</th><th>Tent Model</th><th>Customer Name</th><th>Phone Number</th><th>City</th></tr>
				</thead>
				<tbody>`)

	if len(orders) == 0 {
		fmt.Fprint(w, `<tr><td colspan="5" style="text-align: center; color: #94a3b8;">Әзірге тапсырыс жоқ.</td></tr>`)
	} else {
		for _, o := range orders {
			fmt.Fprintf(w, `<tr><td>#%d</td><td><span class="badge">%s</span></td><td>%s</td><td>%s</td><td>%s</td></tr>`, o.ID, o.TentName, o.CustomerName, o.Phone, o.DeliveryCity)
		}
	}
	fmt.Fprint(w, `</tbody></table></div></body></html>`)
}

func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	ws, _ := upgrader.Upgrade(w, r, nil)
	defer ws.Close()
	clients[ws] = true
	for {
		if _, _, err := ws.ReadMessage(); err != nil {
			delete(clients, ws)
			break
		}
	}
}

func handleMessages() {
	for {
		tent := <-broadcastCh
		for client := range clients {
			client.WriteJSON(tent)
		}
	}
}