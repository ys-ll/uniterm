package session

import "time"

// Unlike transport keepalives, Ctrl+@ is an actual BBS input byte. Bind it
// to the connected stream, not to views, broadcast groups or auth prompts.
func runBBSKeepAlive(done <-chan struct{}, send func() error) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			select {
			case <-done:
				return
			default:
			}
			if send() != nil {
				return
			}
		}
	}
}
