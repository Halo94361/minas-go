// Command minas-go 启动桌面客户端。
package main

import (
	"log"

	"minas-go/internal/app"
	"minas-go/internal/ui"
)

func main() {
	if err := ui.Run(app.New()); err != nil {
		log.Fatal(err)
	}
}
