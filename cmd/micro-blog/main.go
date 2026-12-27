package main

import "log"

func main() {
	// 建立一個新Http服務
	server, err := InitalizeServer()
	if err != nil {
		log.Fatal("Server initialization error: ", err)
	}
	server.Run()
}
