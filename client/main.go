package main

import (
	"log"

	"tugas4-ckks-store/client/internal/app"
)

func main() {
	if err := app.Run(log.Default()); err != nil {
		log.Fatal(err)
	}
}
