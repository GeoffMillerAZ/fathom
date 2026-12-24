package shop

import (
	"fmt"
	"os"
)

func price() int { return 1 }

func tax() int { return 4 }

func show() { fmt.Println(price()) }

func quit() { os.Exit(1) }
