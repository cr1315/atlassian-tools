// atc は Confluence Cloud のページとフォルダを、手元のアーカイブ（.page.zip / .folder.zip）と行き来させる。
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/cr1315/atlassian-tools/internal/confluence/cli"
)

// version はビルドのときに -ldflags "-X main.version=..." で埋め込む。
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli.Main(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, version)
	stop()
	os.Exit(code)
}
