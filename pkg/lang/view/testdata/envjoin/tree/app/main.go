package main

import "os"

func main() {
	os.Getenv("LISTEN_ADDR")
	os.Getenv("REGION")
	os.LookupEnv("DATABASE_URL")
}
