package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	_ "github.com/go-sql-driver/mysql"
	"google.golang.org/api/option"
)

type Product struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Price    float64 `json:"price"`
	ImageURL string  `json:"image_url"`
}

var firebaseAuth *auth.Client

func corsMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next(w, r)
	}
}

func main() {
	ctx := context.Background()
	opt := option.WithCredentialsFile("serviceAccountKey.json")
	app, err := firebase.NewApp(ctx, nil, opt)
	if err != nil {
		log.Fatal("Gagal init Firebase:", err)
	}
	firebaseAuth, err = app.Auth(ctx)
	if err != nil {
		log.Fatal("Gagal init Firebase Auth:", err)
	}

	db, err := sql.Open("mysql", "root:@tcp(127.0.0.1:3306)/bag_store")
	if err != nil {
		log.Fatal("Gagal konek database:", err)
	}
	defer db.Close()

	if err = db.Ping(); err != nil {
		log.Fatal("Database tidak merespon:", err)
	}
	fmt.Println("Database terhubung!")

	// ✅ Baca token dari body, return access_token di dalam data
	http.HandleFunc("/v1/auth/verify-token", corsMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.Method != http.MethodPost {
			http.Error(w, "Method tidak diizinkan", http.StatusMethodNotAllowed)
			return
		}

		// ✅ Baca firebase_token dari body
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "Request body tidak valid",
			})
			return
		}

		idToken := body["firebase_token"]
		if idToken == "" {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "firebase_token tidak ditemukan",
			})
			return
		}

		token, err := firebaseAuth.VerifyIDToken(ctx, idToken)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": "Token tidak valid: " + err.Error(),
			})
			return
		}

		// ✅ Return sesuai yang dibaca Flutter: response.data['data']['access_token']
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"message": "Token valid",
			"data": map[string]string{
				"access_token": token.UID,
			},
		})
	}))

	http.HandleFunc("/v1/products", corsMiddleware(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.Method != http.MethodGet {
			http.Error(w, "Method tidak diizinkan", http.StatusMethodNotAllowed)
			return
		}

		rows, err := db.Query("SELECT id, name, price, image_url FROM products")
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"message": err.Error(),
			})
			return
		}
		defer rows.Close()

		var products []Product
		for rows.Next() {
			var p Product
			if err := rows.Scan(&p.ID, &p.Name, &p.Price, &p.ImageURL); err != nil {
				continue
			}
			products = append(products, p)
		}

		if products == nil {
			products = []Product{}
		}

		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"message": "Berhasil mengambil data produk",
			"data":    products,
		})
	}))

	port := ":8080"
	fmt.Printf("Backend Bag Store jalan di http://192.168.1.106%s\n", port)
	log.Fatal(http.ListenAndServe(port, nil))
}