//go:build !windows

package steamclient

type Client struct{}

func Open() (*Client, error) {
	return nil, ErrUnsupported
}

func (c *Client) Self() uint64 {
	return 0
}

func (c *Client) Alive() bool {
	return false
}

func (c *Client) Entries() ([]Entry, error) {
	return nil, ErrUnsupported
}

func (c *Client) Close() {}

func GameRunning() (bool, error) {
	return false, ErrUnsupported
}

func SteamPath() (string, error) {
	return "", ErrUnsupported
}
