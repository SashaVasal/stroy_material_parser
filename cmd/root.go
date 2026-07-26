package cmd

import (
	"fmt"
	"os"
)

// Execute — точка входа CLI. Диспетчеризация по командам.
// TODO: заменить на Cobra (github.com/spf13/cobra), когда добавятся зависимости.
func Execute() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "rest":
		runREST()
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "Использование: stroy_material_parser <команда>")
	fmt.Fprintln(os.Stderr, "Команды:")
	fmt.Fprintln(os.Stderr, "  rest    запустить REST API сервер")
}
