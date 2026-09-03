package main

import (
	"context"
	"fmt"
	"log"

	"github.com/joho/godotenv"

	"foodshop/api/internal/config"
	"foodshop/api/internal/database"
	"foodshop/api/internal/migrations"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatalf("Erreur lors du chargement du fichier .env : %v", err)
	}

	cfg := config.Load()

	conn, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("Erreur de connexion PostgreSQL : %v", err)
	}
	defer conn.Close(context.Background())

	runner := migrations.NewRunner(conn, "migrations")

	if err := runner.Run(); err != nil {
		log.Fatalf("Erreur lors des migrations : %v", err)
	}

	fmt.Println("FoodShop API")
	fmt.Println("Connexion PostgreSQL : OK")
}
