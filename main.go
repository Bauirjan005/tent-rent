package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"

	"github.com/gorilla/websocket"
	_ "modernc.org/sqlite" // ТАЗА GO ДРАЙВЕРІ (CGO ҚАЖЕТ ЕМЕС)
)

// Тент (шатыр) мәліметтерінің құрылымы
type Tent struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Price       float64 `json:"price"`
	Image       string  `json:"image"`
	IsRented    bool    `json:"is_rented"`
}

var db *sql.DB
var clients = make(map[*websocket.Conn]bool)
var broadcastCh = make(chan Tent)
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // Телефон мен басқа құрылғыларға рұқсат беру
	},
}

func main() {
	var err error
	// Жаңа драйвермен деректер қорын қосу (драйвер атауы: "sqlite")
	db, err = sql.Open("sqlite", "./tents_rent.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	initDatabase()

	go handleMessages()

	fs := http.FileServer(http.Dir("./public"))
	http.Handle("/", fs)

	http.HandleFunc("/api/tents", handleGetTents)
	http.HandleFunc("/api/rent", handleRentTent)
	http.HandleFunc("/ws", handleWebSocket)

	log.Println("Server starting on http://0.0.0.0:8081 ...")
	if err := http.ListenAndServe("0.0.0.0:8081", nil); err != nil {
		log.Fatal(err)
	}
}

func initDatabase() {
	statement := `
	CREATE TABLE IF NOT EXISTS tents (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT,
		description TEXT,
		price REAL,
		image TEXT,
		is_rented INTEGER DEFAULT 0
	);`
	_, err := db.Exec(statement)
	if err != nil {
		log.Fatal(err)
	}

	orderStatement := `
	CREATE TABLE IF NOT EXISTS orders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tent_id INTEGER,
		customer_name TEXT,
		phone TEXT,
		delivery_city TEXT,
		FOREIGN KEY(tent_id) REFERENCES tents(id)
	);`
	_, err = db.Exec(orderStatement)
	if err != nil {
		log.Fatal(err)
	}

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
		err := rows.Scan(&t.ID, &t.Name, &t.Description, &t.Price, &t.Image, &isRentedInt)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	_, err := db.Exec("INSERT INTO orders (tent_id, customer_name, phone, delivery_city) VALUES (?, ?, ?, ?)",
		req.ID, req.Name, req.Phone, req.City)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = db.Exec("UPDATE tents SET is_rented = 1 WHERE id = ?", req.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var t Tent
	var isRentedInt int
	db.QueryRow("SELECT id, name, description, price, image, is_rented FROM tents WHERE id = ?", req.ID).
		Scan(&t.ID, &t.Name, &t.Description, &t.Price, &t.Image, &isRentedInt)
	t.IsRented = isRentedInt == 1

	broadcastCh <- t
	w.WriteHeader(http.StatusOK)
}

func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("WebSocket Upgrade Error:", err)
		return
	}
	defer ws.Close()

	clients[ws] = true
	log.Println("Жаңа құрылғы қосылды")

	for {
		_, _, err := ws.ReadMessage()
		if err != nil {
			delete(clients, ws)
			break
		}
	}
}

func handleMessages() {
	for {
		tent := <-broadcastCh
		for client := range clients {
			err := client.WriteJSON(tent)
			if err != nil {
				log.Println("WebSocket Error:", err)
				client.Close()
				delete(clients, client)
			}
		}
	}
}
