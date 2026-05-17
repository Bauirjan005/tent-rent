// public/app.js
document.addEventListener('DOMContentLoaded', () => {
    const app = document.getElementById('app');
    let tentsState = [];

    // Initialize application state
    async function fetchTents() {
        try {
            const res = await fetch('/api/tents');
            tentsState = await res.json();
            render();
        } catch (err) {
            console.error("Error fetching tent catalog:", err);
        }
    }

    // Single-responsibility render loop
    function render() {
        if (!tentsState || tentsState.length === 0) {
            app.innerHTML = `<p style="grid-column: 1/-1; text-align: center; color: var(--text-muted);">No tents available at this time.</p>`;
            return;
        }

        app.innerHTML = tentsState.map(tent => `
            <div class="tent-card" id="tent-${tent.id}">
                <img class="tent-img" src="${tent.image}" alt="${tent.name}">
                <div class="tent-info">
                    <h3 class="tent-title">${tent.name}</h3>
                    <p class="tent-desc">${tent.description}</p>
                    <div class="tent-meta">
                        <div class="tent-price">$${tent.price.toFixed(2)}<span> / day</span></div>
                        ${tent.isRented 
                            ? `<span class="badge-rented">Rented Out</span>`
                            : `<button class="btn-rent" data-id="${tent.id}">Rent Now</button>`
                        }
                    </div>
                </div>
            </div>
        `).join('');

        // Attach dynamic execution events
        document.querySelectorAll('.btn-rent').forEach(button => {
            button.addEventListener('click', (e) => rentTent(e.target.dataset.id));
        });
    }

    // Action dispatch to Go backend API
    async function rentTent(id) {
    // 1. Collect user checkout details
    const name = prompt("Enter your Name / Имя:");
    if (!name) return;
    
    const phone = prompt("Enter your Phone Number / Телефон:");
    if (!phone) return;

    const city = prompt("Delivery City in Mangystau (e.g., Aktau, Zhanaozen):", "Aktau");
    if (!city) return;

    // Hardcoded Admin contact details for order processing
    const adminPhoneNumber = "+7 (777) 392-392-5306"; 

    try {
        const response = await fetch('/api/rent', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ 
                id: parseInt(id, 10),
                name: name,
                phone: phone,
                city: city
            })
        });
        
        if (!response.ok) throw new Error("Transaction processing failed");
        
        // 2. Clear visual modal alert displaying the admin phone configuration
        alert(
            `✨ Order Successfully Placed!\n\n` +
            `📍 Delivery Region: Mangystau, ${city}\n` +
            `📞 Please contact our Admin to confirm your delivery setup:\n` +
            `   👉 Phone/WhatsApp: ${adminPhoneNumber}`
        );

    } catch (err) {
        console.error("Rental transaction error:", err);
        alert("An error occurred while saving your order. Please try again.");
    }
}

    // Establish WebSocket stream for global synchronization
    function connectWebSocket() {
        const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
        const ws = new WebSocket(`${protocol}//${window.location.host}/ws`);

        ws.onmessage = (event) => {
            const updatedTent = JSON.parse(event.data);
            
            // In-place structural updates without full-page reloads
            tentsState = tentsState.map(t => t.id === updatedTent.id ? updatedTent : t);
            render();
        };

        ws.onclose = () => {
            setTimeout(connectWebSocket, 3000); // Back-off reconnect loop
        };
    }

    // Bootstrap app
    fetchTents();
    connectWebSocket();
});