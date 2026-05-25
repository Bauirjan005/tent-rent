document.addEventListener('DOMContentLoaded', () => {
    const app = document.getElementById('app');
    let tentsState = [];
    let currentTentId = null; 

    async function fetchTents() {
        try {
            const res = await fetch('/api/tents');
            tentsState = await res.json();
            render();
        } catch (err) {
            console.error("Error fetching tent catalog:", err);
        }
    }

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
                            : `<button class="btn-rent" data-id="${tent.id}" data-name="${tent.name}">Rent Now</button>`
                        }
                    </div>
                </div>
            </div>
        `).join('');

        document.querySelectorAll('.btn-rent').forEach(button => {
            button.addEventListener('click', (e) => {
                openOrderModal(e.target.dataset.id, e.target.dataset.name);
            });
        });
    }

    window.openOrderModal = function(id, name) {
        currentTentId = id;
        document.getElementById('tentId').value = id;
        document.getElementById('modalTentTitle').innerText = `Tent model: ${name}`;
        document.getElementById('orderModal').style.display = 'flex';
    }

    window.closeModal = function() {
        document.getElementById('orderModal').style.display = 'none';
        document.getElementById('orderForm').reset();
    }

    document.getElementById('orderForm').addEventListener('submit', async (e) => {
        e.preventDefault(); 

        const id = currentTentId;
        const name = document.getElementById('clientName').value;
        const phone = document.getElementById('clientPhone').value;
        const city = "Aktau"; 

        const adminPhoneNumber = "+7 (777) 392-5306"; 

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
            
            closeModal();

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
    });

    function connectWebSocket() {
        const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
        const ws = new WebSocket(`${protocol}//${window.location.host}/ws`);

        ws.onmessage = (event) => {
            const updatedTent = JSON.parse(event.data);
            
            tentsState = tentsState.map(t => t.id === updatedTent.id ? updatedTent : t);
            render();
        };

        ws.onclose = () => {
            setTimeout(connectWebSocket, 3000);
        };
    }

    fetchTents();
    connectWebSocket();
});