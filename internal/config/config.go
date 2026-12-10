package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                 string
	AppEnv               string
	MongoURI             string
	CORSOrigin           string
	MidtransServerKey    string
	MidtransIsProduction bool
}

func Load() *Config {
	_ = godotenv.Load()

	port := getEnv("PORT", "5000")
	appEnv := getEnv("NODE_ENV", "development")
	mongoURI := os.Getenv("MONGODB_URI")
	if mongoURI == "" {
		mongoURI = os.Getenv("MONGO_URI")
	}
	if mongoURI == "" {
		mongoURI = "mongodb://127.0.0.1:27017/kas_osis"
	}

	return &Config{
		Port:                 port,
		AppEnv:               appEnv,
		MongoURI:             mongoURI,
		CORSOrigin:           getEnv("CORS_ORIGIN", "*"),
		MidtransServerKey:    os.Getenv("MIDTRANS_SERVER_KEY"),
		MidtransIsProduction: os.Getenv("MIDTRANS_IS_PRODUCTION") == "true",
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
