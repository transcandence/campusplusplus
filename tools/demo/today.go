//go:build ignore

package main

import (
        "fmt"
        "time"
)

func main() {
        loc, err := time.LoadLocation("Africa/Casablanca")
        if err != nil {
                panic(err)
        }
        fmt.Println(time.Now().In(loc).Format("2006-01-02"))
}
