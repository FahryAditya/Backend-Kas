# 🚀 Backend Kas OSIS REST API (Golang + Chi + MongoDB)

RESTful API Backend untuk aplikasi **Kas OSIS**, dibangun menggunakan **Golang** (`go-chi/chi/v5`) dan **MongoDB** untuk performa tinggi dan konsumsi memori rendah di VPS.

---

## 🛠️ Persyaratan Lingkungan
- **Go:** v1.24 ke atas (atau gunakan Docker)
- **MongoDB:** MongoDB lokal (`mongodb://127.0.0.1:27017/kas_osis`) atau MongoDB Atlas

---

## ⚙️ Cara Menjalankan

### 1. Konfigurasi Environment (`.env`)
Salin `.env.example` menjadi `.env` dan sesuaikan nilainya:
```env
PORT=5000
NODE_ENV=development
MONGO_URI=mongodb://127.0.0.1:27017/kas_osis
CORS_ORIGIN=*

MIDTRANS_MERCHANT_ID=
MIDTRANS_CLIENT_KEY=
MIDTRANS_SERVER_KEY=
MIDTRANS_IS_PRODUCTION=false
```

### 2. Seeding Konfigurasi Awal
```bash
go run ./cmd/seed
```

### 3. Menjalankan Server
```bash
# Mode development
go run ./cmd/server

# Build binary statis untuk VPS
CGO_ENABLED=0 go build -ldflags="-s -w" -o kas-server ./cmd/server
CGO_ENABLED=0 go build -ldflags="-s -w" -o kas-seed ./cmd/seed
./kas-server
```

### 4. Menjalankan via Docker
```bash
docker build -t kas-osis-go .
docker run -d --env-file .env -p 5000:5000 kas-osis-go
```

---

## 📋 Daftar Endpoint API (`/api`)

- **Status & Health:** `GET /`, `GET /api/health`
- **Pengaturan (`/api/settings`):** `GET /`, `PUT /`, `POST /categories`, `DELETE /categories/:name`
- **Anggota (`/api/members`):** `GET /`, `GET /:id`, `POST /`, `POST /bulk`, `PUT /:id`, `DELETE /:id`
- **Transaksi (`/api/transactions`):** `GET /`, `POST /`, `PUT /:id`, `DELETE /`, `DELETE /:id`, `POST /kas-payment`, `POST /kas-payment/bulk`
- **Laporan (`/api/reports`):** `GET /summary`
- **Pembayaran QRIS / Midtrans (`/api/payment`):** `POST /create-order`, `GET /status/:orderId`, `GET|POST /webhook`, `POST /simulate/:orderId`
- **Agenda (`/api/agendas`):** `GET /`, `GET /:id`, `POST /`, `DELETE /:id`, `POST /:id/pay`, `POST /:id/cancel`, `POST /:id/bulk-pay`
