// Command fakeserver runs the in-memory OpenTodo stand-in so otclip can be
// tried without a server:
//
//	go run ./internal/fakeserver/cmd [-passphrase "correct horse"]
//
// then, in another terminal, run otclip with the printed environment.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/jessejcollins/opentodo-cli-plus/internal/fakeserver"
)

func main() {
	pass := flag.String("passphrase", "", "turn on end-to-end encryption with this passphrase")
	flag.Parse()
	s, err := fakeserver.New(fakeserver.Options{Passphrase: *pass})
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	fmt.Printf("export OPENTODO_SERVER=%s OPENTODO_TOKEN=%s\n", s.URL, fakeserver.Token)
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	<-c
}
