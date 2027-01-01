package main

import (
	"fmt"
	"log"
	"os"
)

func main() {
	if len(os.Args) > 1 {
		if err := runCommand(os.Args[1:], os.Stdin); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// 建立一個新Http服務
	server, err := InitalizeServer()
	if err != nil {
		log.Fatal("Server initialization error: ", err)
	}
	server.Run()
}
