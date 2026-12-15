package main

import (
	"fmt"
	"os"

	"github.com/adarsh-kishore786/kintsugi/store"
)

func main() {
	c := store.New(3)

	check := func(ok bool, msg string) {
		status := "ok"
		if !ok {
			status = "FAIL"
		}
		fmt.Printf("%-42s %s\n", msg, status)
		if !ok {
			os.Exit(1)
		}
	}

	ack := c.Put("alpha", "1")
	check(ack, "Put(alpha,1) acknowledged")

	v, found := c.Get("alpha")
	check(found && v == "1", fmt.Sprintf("Get(alpha) == \"1\" (got %q, found=%v)", v, found))

	ack = c.Put("beta", "2")
	check(ack, "Put(beta,2) acknowledged")

	ack = c.Delete("alpha")
	check(ack, "Delete(alpha) acknowledged")

	_, found = c.Get("alpha")
	check(!found, "Get(alpha) after delete: not found")

	v, found = c.Get("beta")
	check(found && v == "2", fmt.Sprintf("Get(beta) == \"2\" (got %q, found=%v)", v, found))

	fmt.Println("store v0: synchronous baseline holds")
}
