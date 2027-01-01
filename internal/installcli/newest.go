package installcli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"underswell/internal/newer"
)

// curlUnreachable are curl's exits for a network that does not reach the address.
var curlUnreachable = []int{5, 6, 7, 28}

// newestPublished is the newest published version (design B1, step 3): the releases page redirects its
// "latest" address to the version's page. curl asks, as the install line does, so a proxy, a company
// certificate and ~/.curlrc work the same. It writes nothing.
func newestPublished(ctx context.Context, env Env) (string, error) {
	address := newer.Releases + "/latest"
	res, err := env.Runner.Run(ctx, Cmd{Name: "curl", Args: []string{"-sSI", "--no-location", "--proto", "=https",
		"--max-time", "20", "-o", "/dev/null", "-w", "%{http_code} %{redirect_url}", address}})
	if err != nil {
		return "", fmt.Errorf("curl could not be run: %w; nothing was changed", err)
	}
	if res.Exit != 0 {
		return "", unreachable(res)
	}
	status, location, _ := strings.Cut(strings.TrimSpace(res.Stdout), " ")
	switch {
	case status == "403" || status == "429":
		return "", fmt.Errorf("GitHub is limiting requests now (%s): nothing was changed; run underswell upgrade again in some minutes", status)
	case len(status) == 3 && status[0] == '5':
		return "", fmt.Errorf("GitHub answered %s: nothing was changed; run underswell upgrade again later", status)
	}
	if v, ok := newer.Published(location); ok && slices.Contains([]string{"301", "302"}, status) {
		return v, nil
	}
	return "", fmt.Errorf("no published version was found at %s: nothing was changed", address)
}

// unreachable is the refusal of a curl that did not get an answer.
func unreachable(res Result) error {
	return fmt.Errorf("GitHub could not be reached (%s): nothing was changed; look at the network and run underswell upgrade again",
		lastLine(res.Stderr))
}
