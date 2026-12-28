package proxy

// Ready says whether the proxy can decide: the destination policy is read again for every request (an interface or a
// gateway that appears after the start is in it), and a proxy that cannot establish it refuses every request. A server
// calls Ready before it serves and does not serve when it fails.
func (p *Proxy) Ready() error {
	if p.policy == nil {
		return nil
	}
	_, err := p.policy()
	return err
}
