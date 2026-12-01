package wican

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"macstream/internal/diag"
)

type Client struct {
	base     string
	http     *http.Client
	Firmware string
}

func Open(address string) (*Client, error) {
	address = strings.TrimSpace(address)
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	endpoint, err := url.Parse(address)
	if err != nil || endpoint.Scheme != "http" || endpoint.Hostname() == "" || endpoint.User != nil ||
		(endpoint.Path != "" && endpoint.Path != "/") || endpoint.RawQuery != "" || endpoint.Fragment != "" {
		return nil, errors.New("enter the local WiCAN hostname or IP address")
	}
	client := &Client{
		base: "http://" + endpoint.Host,
		http: &http.Client{
			Timeout:   4 * time.Second,
			Transport: &http.Transport{DialContext: dialLocal},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
	var info struct {
		Device   string `json:"device_type"`
		Firmware string `json:"fw_version"`
	}
	if err := client.call(http.MethodGet, "/api/info", nil, &info); err != nil {
		client.Close()
		return nil, err
	}
	if info.Device != "wican_pro" || !strings.HasPrefix(strings.TrimPrefix(info.Firmware, "v"), "6.") {
		client.Close()
		return nil, errors.New("the endpoint must identify as a WiCAN Pro running firmware v6")
	}
	client.Firmware = info.Firmware
	return client, nil
}

func dialLocal(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	family := "ip"
	if strings.HasSuffix(strings.TrimSuffix(strings.ToLower(host), "."), ".local") {
		// WiCAN advertises IPv4. macOS can wait for an absent AAAA record.
		family = "ip4"
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, family, host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	last := errors.New("WiCAN must resolve to a local address")
	for _, ip := range ips {
		if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			last = err
		}
	}
	return nil, last
}

func (c *Client) Close() { c.http.CloseIdleConnections() }

func (c *Client) call(method, path string, payload []byte, result any) error {
	request, err := http.NewRequest(method, c.base+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body := io.LimitReader(response.Body, 64<<10)
	if response.StatusCode != http.StatusOK {
		var problem struct{ Error string }
		if json.NewDecoder(body).Decode(&problem) == nil && problem.Error != "" {
			return fmt.Errorf("WiCAN HTTP %d: %s", response.StatusCode, problem.Error)
		}
		return fmt.Errorf("WiCAN HTTP %d for %s", response.StatusCode, path)
	}
	if err := json.NewDecoder(body).Decode(result); err != nil {
		return fmt.Errorf("invalid WiCAN response: %w", err)
	}
	return nil
}

func (c *Client) Request(address uint32, payload ...byte) ([]byte, error) {
	if !diagnosticRead(address, payload) {
		return nil, errors.New("request is outside the supported diagnostic reads")
	}
	if payload[0] == 0x01 {
		return c.readStandardPID(payload[1])
	}
	request := struct {
		TX   string `json:"tx_id"`
		RX   string `json:"rx_id"`
		Data string `json:"data"`
	}{fmt.Sprintf("%03X", address), fmt.Sprintf("%03X", address+8), fmt.Sprintf("% X", payload)}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	var reply struct {
		OK       bool
		Positive bool
		Response string
		Error    string
	}
	if err := c.call(http.MethodPost, "/api/uds/request", body, &reply); err != nil {
		return nil, err
	}
	if reply.Response == "" {
		if reply.Error != "" {
			return nil, fmt.Errorf("WiCAN diagnostic read: %s", reply.Error)
		}
		return nil, diag.ErrNoReply
	}
	data, err := hex.DecodeString(strings.Join(strings.Fields(reply.Response), ""))
	if err != nil || len(data) == 0 {
		return nil, errors.New("invalid diagnostic bytes from WiCAN")
	}
	if len(data) >= 3 && data[0] == 0x7F && data[1] == payload[0] {
		return nil, fmt.Errorf("ECU declined service (NRC 0x%02X)", data[2])
	}
	if !reply.OK || !reply.Positive || data[0] != payload[0]+0x40 {
		return nil, errors.New("unexpected ECU response from WiCAN")
	}
	return data, nil
}

func (c *Client) readStandardPID(pid byte) ([]byte, error) {
	// Use the same OBD chip path as WiCAN's standard-PID discovery.
	request := fmt.Appendf(nil, `{"cmd":"01%02X","type":"std"}`, pid)
	var reply struct {
		OK      bool
		Payload string
		Error   string
	}
	if err := c.call(http.MethodPost, "/api/autopid/test", request, &reply); err != nil {
		return nil, err
	}
	if !reply.OK {
		if reply.Error != "" {
			return nil, fmt.Errorf("WiCAN standard PID: %s", reply.Error)
		}
		return nil, diag.ErrNoReply
	}
	frame, err := hex.DecodeString(strings.Join(strings.Fields(reply.Payload), ""))
	if err != nil || len(frame) < 3 || frame[0] < 2 || frame[0] > 7 ||
		int(frame[0]) >= len(frame) || frame[1] != 0x41 || frame[2] != pid {
		return nil, errors.New("invalid standard PID reply from WiCAN")
	}
	return frame[1 : 1+int(frame[0])], nil
}

type Door uint16

const (
	FrontRightDoor Door = 0x1019
	FrontLeftDoor  Door = 0x101A
	RearRightDoor  Door = 0x101B
	RearLeftDoor   Door = 0x101C
)

// DoorLocked reads one of the four Main Body lock positions.
func (c *Client) DoorLocked(door Door) (bool, error) {
	switch door {
	case FrontRightDoor, FrontLeftDoor, RearRightDoor, RearLeftDoor:
	default:
		return false, errors.New("unknown door lock position identifier")
	}
	value, err := c.readMainBodyBinary(uint16(door))
	return err == nil && value == 0, err
}

func (c *Client) RearGlassClosed() (bool, error) {
	value, err := c.readMainBodyBinary(0x11E5)
	return err == nil && value == 0, err
}

func (c *Client) ManualHeadlightsSelected() (bool, error) {
	value, err := c.readMainBodyBinary(0x1073)
	return value == 1, err
}

type OpeningSensor uint16

const (
	FrontRightAjar OpeningSensor = 0x1025
	FrontLeftAjar  OpeningSensor = 0x1026
	RearRightAjar  OpeningSensor = 0x1027
	RearLeftAjar   OpeningSensor = 0x1028
	HoodAjar       OpeningSensor = 0x102C
	TailgateAjar   OpeningSensor = 0x11E4
	TailgateLock   OpeningSensor = 0x11E9
)

// OpeningValue probes a catalog signal. Its raw value needs validation on the truck.
func (c *Client) OpeningValue(sensor OpeningSensor) (byte, error) {
	switch sensor {
	case FrontRightAjar, FrontLeftAjar, RearRightAjar, RearLeftAjar, HoodAjar, TailgateAjar, TailgateLock:
		return c.readMainBodyBinary(uint16(sensor))
	default:
		return 0, errors.New("unknown opening sensor")
	}
}

const MechanicalWindowCloseID uint16 = 0x224A

// ReadCustomizeRecord reads a known Main Body preference as raw bytes.
func (c *Client) ReadCustomizeRecord(id uint16) ([]byte, error) {
	switch id {
	case 0x221B, MechanicalWindowCloseID, 0x224C, 0x224D, 0x2275, 0x2276, 0x2310, 0x22B5:
		return c.readMainBodyRecord(id)
	default:
		return nil, errors.New("unknown Main Body preference identifier")
	}
}

func (c *Client) ReadMechanicalWindowClose() (bool, error) {
	data, err := c.ReadCustomizeRecord(MechanicalWindowCloseID)
	if err != nil {
		return false, err
	}
	if len(data) != 1 || data[0] > 1 {
		return false, fmt.Errorf("unexpected metal-key window-close record: % X", data)
	}
	return data[0] == 1, nil
}

// SetMechanicalWindowClose changes only the one-byte factory preference.
func (c *Client) SetMechanicalWindowClose(enabled bool) error {
	current, err := c.ReadMechanicalWindowClose()
	if err != nil {
		return fmt.Errorf("could not read the current setting: %w", err)
	}
	if current == enabled {
		return nil
	}
	var value byte
	if enabled {
		value = 1
	}
	if _, err := c.mainBodyRequest(0x10, []byte{0x03}); err != nil {
		return fmt.Errorf("could not enter the extended Main Body session: %w", err)
	}
	id := MechanicalWindowCloseID
	_, writeErr := c.mainBodyRequest(0x2E, []byte{byte(id >> 8), byte(id)}, value)
	_, sessionErr := c.mainBodyRequest(0x10, []byte{0x01})
	// A lost adapter reply can still leave the ECU changed. Verify before reporting the outcome.
	actual, readErr := c.ReadMechanicalWindowClose()
	if readErr != nil {
		return fmt.Errorf("could not verify the setting after the write attempt: %w", errors.Join(writeErr, sessionErr, readErr))
	}
	if actual != enabled {
		if err := errors.Join(writeErr, sessionErr); err != nil {
			return fmt.Errorf("setting unchanged: %w", err)
		}
		return errors.New("ECU acknowledged the write but readback shows the previous setting")
	}
	if sessionErr != nil {
		return fmt.Errorf("setting verified, but ECU did not confirm the return to the default session: %w", sessionErr)
	}
	return nil
}

type MainBodyRecord struct {
	ID   uint16
	Data []byte
	Err  error
}

type MainBodyNRC byte

func (code MainBodyNRC) Error() string {
	return fmt.Sprintf("ECU returned negative response code 0x%02X", byte(code))
}

var ErrMainBodySegmented = errors.New("matching ISO-TP first frame received")

// MainBodyEvidence reads a fixed list of identity and control-related records.
func (c *Client) MainBodyEvidence() []MainBodyRecord {
	ids := []uint16{uint16(FrontLeftDoor), 0xF181, 0xF186, 0x2820, 0x221B}
	records := make([]MainBodyRecord, 0, len(ids))
	for _, id := range ids {
		data, err := c.readMainBodyRecord(id)
		records = append(records, MainBodyRecord{ID: id, Data: data, Err: err})
	}
	return records
}

func (c *Client) readMainBodyBinary(id uint16) (byte, error) {
	data, err := c.readMainBodyRecord(id)
	if err != nil {
		return 0, err
	}
	if data[0] > 1 {
		return 0, fmt.Errorf("unknown Main Body value for 0x%04X: 0x%02X", id, data[0])
	}
	return data[0], nil
}

func (c *Client) readMainBodyRecord(id uint16) ([]byte, error) {
	return c.mainBodyRequest(0x22, []byte{byte(id >> 8), byte(id)})
}

func (c *Client) mainBodyRequest(service byte, identifier []byte, data ...byte) ([]byte, error) {
	request := fmt.Appendf(nil, `{"cmd":"%02X%X%X","init":"ATSH750;ATCEA40;ATCER40;ATCRA758;","type":"specific"}`, service, identifier, data)
	var reply struct {
		OK      bool
		Payload string
		Raw     string
		Error   string
	}
	if err := c.call(http.MethodPost, "/api/autopid/test", request, &reply); err != nil {
		return nil, err
	}
	if !reply.OK {
		// The adapter can report a negative ECU response as a failed test.
		for _, response := range []string{reply.Payload, reply.Raw} {
			var code MainBodyNRC
			if _, err := parseMainBodyReply(service, identifier, response); errors.As(err, &code) || errors.Is(err, ErrMainBodySegmented) {
				return nil, err
			}
		}
		if reply.Error != "" {
			return nil, fmt.Errorf("WiCAN Main Body request failed: %.160s", reply.Error)
		}
		return nil, diag.ErrNoReply
	}
	return parseMainBodyReply(service, identifier, reply.Payload)
}

func parseMainBodyReply(service byte, identifier []byte, response string) ([]byte, error) {
	frame, err := hex.DecodeString(strings.Join(strings.Fields(response), ""))
	if err != nil || len(frame) < 4 || frame[0] != 0x40 {
		return nil, fmt.Errorf("invalid Main Body reply for %02X %X", service, identifier)
	}
	prefix := append([]byte{service + 0x40}, identifier...)
	if service == 0x22 && frame[1]&0xF0 == 0x10 && (int(frame[1]&0xF)<<8|int(frame[2])) > 6 &&
		bytes.HasPrefix(frame[3:], prefix) {
		return nil, ErrMainBodySegmented
	}
	length := int(frame[1])
	if length >= 2 && length <= 6 && length+2 <= len(frame) {
		payload := frame[2 : length+2]
		if length == 3 && bytes.HasPrefix(payload, []byte{0x7F, service}) {
			return nil, MainBodyNRC(payload[2])
		}
		if bytes.HasPrefix(payload, prefix) {
			switch service {
			case 0x10:
				if length == 6 {
					return payload[len(prefix):], nil
				}
			case 0x22:
				if length > len(prefix) {
					return payload[len(prefix):], nil
				}
			case 0x2E:
				if length == len(prefix) {
					return nil, nil
				}
			}
		}
	}
	return nil, fmt.Errorf("unexpected Main Body reply for %02X %X", service, identifier)
}

func diagnosticRead(address uint32, data []byte) bool {
	if address == 0x7E0 {
		return len(data) == 2 && (data[0] == 0x01 || (data[0] == 0x09 && data[1] == 0x02)) ||
			len(data) == 1 && (data[0] == 0x03 || data[0] == 0x07 || data[0] == 0x0A)
	}
	switch address {
	case 0x780, 0x7B0, 0x7C0, 0x7D2:
		return bytes.Equal(data, []byte{0x19, 0x02, 0xFF})
	}
	return false
}
