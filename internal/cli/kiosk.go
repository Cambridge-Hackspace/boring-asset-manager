package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/kiosk"
	"github.com/Cambridge-Hackspace/boring-asset-manager/internal/relay"
)

// KioskOptions are how bam kiosk is run (docs/kiosks.md).
type KioskOptions struct {
	// State is where the machine's pairing is kept, as bam join kept it;
	// empty, it is where MachineStatePath says.
	State string
	// TokenEnv names a variable holding a person's own API token, to run
	// flows as them, from a desk, at URL: no pairing is read then.
	TokenEnv string
	URL      string
	// Idle is how long with nothing typed before a run is given up; Exit,
	// whether an interrupt at the home screen leaves the kiosk.
	Idle time.Duration
	Exit bool
	// Plain draws a line at a time, as for a serial terminal or a
	// teletype, where the screen would otherwise be filled (#425).
	Plain bool
}

// KioskRun runs flows at this terminal (#413) until it goes away, ctx
// ends, or, where it may, someone leaves it: as the paired machine,
// holding the kiosk job, or as a person with their own token. interrupt
// is the terminal's interrupt key.
func KioskRun(ctx context.Context, o KioskOptions, in io.Reader, out io.Writer, interrupt <-chan struct{}) error {
	client, err := kioskClient(o)
	if err != nil {
		return err
	}
	// Asked before anything is drawn, so that a machine not given the
	// job, or a token that is not a person's, is told so plainly.
	check, cancel := context.WithTimeout(ctx, 30*time.Second)
	_, err = client.Me(check)
	cancel()
	var refused *kiosk.APIError
	if errors.As(err, &refused) {
		return fmt.Errorf("%s refused this kiosk (%d): %s", client.Base, refused.Status, refused.Message)
	}
	// A server that is not answering yet is waited for at the screen, as
	// one that stops answering later is: a kiosk may start before it.
	if err != nil && !errors.Is(err, kiosk.ErrUnreachable) {
		return err
	}
	k := &kiosk.Kiosk{Client: client, Screen: kiosk.NewScreen(out, o.Plain), Input: kiosk.NewInput(in, interrupt),
		Options: kiosk.Options{Idle: o.Idle, Exit: o.Exit}}
	return k.Run(ctx)
}

// kioskClient is the kiosk's end of the API, as the machine paired here
// or, with a token, as a person.
func kioskClient(o KioskOptions) (*kiosk.Client, error) {
	if o.TokenEnv != "" {
		token := strings.TrimSpace(os.Getenv(o.TokenEnv))
		if token == "" {
			return nil, fmt.Errorf("$%s is empty: it holds the API token to run flows as", o.TokenEnv)
		}
		if o.URL == "" {
			return nil, errors.New("give BAM!'s address with a token, as bam kiosk --token-env BAM_TOKEN https://bam.example.org")
		}
		return &kiosk.Client{Base: strings.TrimSuffix(o.URL, "/"), Authorization: "Bearer " + token}, nil
	}
	path := MachineStatePath(o.State)
	p, err := relay.LoadPairing(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("no pairing is kept at %s: pair this machine first, with bam join, and give it the kiosk job under Admin › Machines; or run flows as yourself, with --token-env", path)
	}
	if err != nil {
		return nil, err
	}
	if p.Main == "" || p.Credential == "" {
		return nil, fmt.Errorf("%s holds no pairing to act with: pair this machine again, with bam join", path)
	}
	if o.URL != "" && strings.TrimSuffix(o.URL, "/") != p.Main {
		return nil, fmt.Errorf("this machine is paired with %s, not %s: leave the address out, or run flows as yourself, with --token-env", p.Main, o.URL)
	}
	return &kiosk.Client{Base: p.Main, Authorization: kiosk.MachineScheme + " " + p.Credential}, nil
}
