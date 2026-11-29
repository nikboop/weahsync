// Проверка этапа 0: запускается ли на читалке статический бинарник Go
// и может ли он слушать сетевой порт.
package main

import (
	"fmt"
	"net"
	"os"
	"runtime"
)

func main() {
	fmt.Println("hello from go:", runtime.Version(), runtime.GOOS, runtime.GOARCH, "cpus:", runtime.NumCPU())

	ln, err := net.Listen("tcp", ":8081")
	if err != nil {
		fmt.Println("listen :8081 FAILED:", err)
		os.Exit(1)
	}
	fmt.Println("listen :8081 ok:", ln.Addr())
	ln.Close()

	addrs, err := net.InterfaceAddrs()
	fmt.Println("addrs:", addrs, err)
}
