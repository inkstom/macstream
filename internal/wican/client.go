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
	// Log, when set, sees each Main Body and Signal Map command: they bypass Request, so a wrapping bus can't.
	Log func(command, raw string, err error)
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
	if !diagnosticAllowed(address, payload) {
		return nil, errors.New("request is outside the supported diagnostic services")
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
	if _, err := c.mainBodyRequest(mainBodyInit, 0x10, []byte{0x03}); err != nil {
		return fmt.Errorf("could not enter the extended Main Body session: %w", err)
	}
	id := MechanicalWindowCloseID
	_, writeErr := c.mainBodyRequest(mainBodyInit, 0x2E, []byte{byte(id >> 8), byte(id)}, value)
	_, sessionErr := c.mainBodyRequest(mainBodyInit, 0x10, []byte{0x01})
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

var ErrMainBodySegmented = errors.New("incomplete Main Body ISO-TP response")

const mainBodyInit = "ATSH750;ATCEA40;ATCER40;ATCRA758;"

// MainBodyEvidence reads a fixed list of identity, settings, and status records.
func (c *Client) MainBodyEvidence() []MainBodyRecord {
	ids := []uint16{uint16(FrontLeftDoor), 0xF181, 0xF186, 0x2820, 0x221B, 0x11E5, 0x1073}
	records := make([]MainBodyRecord, 0, len(ids))
	for _, id := range ids {
		init := mainBodyInit
		switch id {
		case 0xF181:
			// Extended-address flow control must include the target address.
			init += "ATFCSH750;ATFCSD40300000;ATFCSM1;"
		case 0xF186, 0x2820:
			init += "ATFCSM0;ATAT0;ATSTFA;"
		case 0x221B:
			// Restore the adapter's automatic timing after the slower reads.
			init += "ATFCSM0;ATAT1;ATST32;"
		}
		data, err := c.mainBodyRequest(init, 0x22, []byte{byte(id >> 8), byte(id)})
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
	return c.mainBodyRequest(mainBodyInit, 0x22, []byte{byte(id >> 8), byte(id)})
}

func (c *Client) mainBodyRequest(init string, service byte, identifier []byte, data ...byte) ([]byte, error) {
	request := fmt.Appendf(nil, `{"cmd":"%02X%X%X","init":%q,"type":"specific"}`, service, identifier, data, init)
	var reply struct {
		OK      bool
		Payload string
		Raw     string
		Error   string
	}
	err := c.call(http.MethodPost, "/api/autopid/test", request, &reply)
	if c.Log != nil {
		c.Log(string(request), reply.Raw, err)
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(reply.Payload) == "" && strings.EqualFold(strings.TrimSpace(reply.Raw), "NO DATA") {
		return nil, fmt.Errorf("%w: WiCAN reported NO DATA", diag.ErrNoReply)
	}
	var parseErr error
	for _, response := range []string{reply.Payload, mainBodyRawPayload(reply.Raw)} {
		if strings.TrimSpace(response) == "" {
			continue
		}
		data, err := parseMainBodyReply(service, identifier, response)
		var code MainBodyNRC
		if (reply.OK && err == nil) || errors.As(err, &code) {
			return data, err
		}
		if parseErr == nil || errors.Is(err, ErrMainBodySegmented) {
			parseErr = err
		}
	}
	if !reply.OK && !errors.Is(parseErr, ErrMainBodySegmented) {
		if reply.Error != "" {
			return nil, fmt.Errorf("WiCAN Main Body request failed: %.160s", reply.Error)
		}
		return nil, diag.ErrNoReply
	}
	if parseErr != nil {
		return nil, parseErr
	}
	return nil, diag.ErrNoReply
}

// SignalECU names a module the Signal Map reads with service 0x22 only.
type SignalECU string

const (
	MainBodyECU       SignalECU = "Main Body"
	EngineECU         SignalECU = "Engine"
	AirConditionerECU SignalECU = "Air Conditioner"
)

// Route addresses one module: an 11-bit request ID that answers at ID+8, or a target behind the body gateway, which
// takes requests at 0x750 and answers at 0x758 with the target in the first data byte.
type Route struct {
	Request uint16
	Gateway bool
	Target  byte
}

func (r Route) String() string {
	if r.Gateway {
		return fmt.Sprintf("0x750 / %02X", r.Target)
	}
	return fmt.Sprintf("0x%03X", r.Request)
}

var signalRoutes = map[SignalECU]Route{
	MainBodyECU: {Gateway: true, Target: 0x40},
	// The 2023 Tundra engine ECU answers enhanced reads at 0x700, not 0x7E0.
	EngineECU: {Request: 0x700},
	// The December 4 scan found the A/C ECU (part 8865x) at 0x7C4, answering at 0x7CC.
	AirConditionerECU: {Request: 0x7C4},
}

// RouteOf returns where a signal module answers.
func RouteOf(ecu SignalECU) (Route, bool) {
	route, ok := signalRoutes[ecu]
	return route, ok
}

// ReadDataID reads one Data List record. Read Main Body before Engine in a pass:
// the engine init returns flow control to automatic for later standard PID reads.
func (c *Client) ReadDataID(ecu SignalECU, id uint16) ([]byte, error) {
	route, ok := signalRoutes[ecu]
	if !ok {
		return nil, errors.New("unknown signal module")
	}
	return c.ReadRouteDataID(route, id)
}

// ReadRouteDataID reads one record with service 0x22 from the module at route.
func (c *Client) ReadRouteDataID(route Route, id uint16) ([]byte, error) {
	data, err := c.routeRequest(route, 0x22, byte(id>>8), byte(id))
	if err != nil {
		return nil, err
	}
	if len(data) < 2 || data[0] != byte(id>>8) || data[1] != byte(id) {
		return nil, fmt.Errorf("unexpected reply from %s for 0x%04X", route, id)
	}
	return data[2:], nil
}

// ReadRouteCodes asks the module at route for every trouble code (0x19 02 FF). The reply starts with its 0x59
// service byte, the form diag.ParseUDSCodes reads.
func (c *Client) ReadRouteCodes(route Route) ([]byte, error) {
	data, err := c.routeRequest(route, 0x19, 0x02, 0xFF)
	if err != nil {
		return nil, err
	}
	return append([]byte{0x59}, data...), nil
}

// ReadRouteFreezeFrame asks for every snapshot record stored with one trouble code (0x19 04 code FF) and returns the
// reply after its service byte: 04, the code, its status, then each record.
func (c *Client) ReadRouteFreezeFrame(route Route, code [3]byte) ([]byte, error) {
	return c.routeRequest(route, 0x19, 0x04, code[0], code[1], code[2], 0xFF)
}

// ClearRouteCodes erases every trouble code group in the module at route (0x14 FF FF FF).
func (c *Client) ClearRouteCodes(route Route) error {
	_, err := c.routeRequest(route, 0x14, 0xFF, 0xFF, 0xFF)
	return err
}

// WriteRouteDataID changes one record with service 0x2E in the extended session, then returns to the default session.
// The caller reads the record back: a lost reply can still leave it changed.
func (c *Client) WriteRouteDataID(route Route, id uint16, data []byte) error {
	if _, err := c.routeRequest(route, 0x10, 0x03); err != nil {
		return fmt.Errorf("could not enter the extended session: %w", err)
	}
	_, writeErr := c.routeRequest(route, append([]byte{0x2E, byte(id >> 8), byte(id)}, data...)...)
	_, sessionErr := c.routeRequest(route, 0x10, 0x01)
	return errors.Join(writeErr, sessionErr)
}

// StartActiveTest enters the extended diagnostic session and takes over output id with InputOutputControlByIdentifier
// (0x2F, short-term adjustment) at state. While it runs, call TesterPresent at least every two seconds; StopActiveTest
// hands the output back. If MacStream stops talking, the ECU's session timeout returns control on its own.
func (c *Client) StartActiveTest(route Route, id uint16, state []byte) error {
	if _, err := c.routeRequest(route, 0x10, 0x03); err != nil {
		return fmt.Errorf("could not enter the extended session: %w", err)
	}
	if _, err := c.routeRequest(route, append([]byte{0x2F, byte(id >> 8), byte(id), 0x03}, state...)...); err != nil {
		return errors.Join(err, c.StopActiveTest(route, id))
	}
	return nil
}

// TesterPresent keeps the extended session open.
func (c *Client) TesterPresent(route Route) error {
	_, err := c.routeRequest(route, 0x3E, 0x00)
	return err
}

// StopActiveTest returns output id to the ECU and the module to the default session.
func (c *Client) StopActiveTest(route Route, id uint16) error {
	_, controlErr := c.routeRequest(route, 0x2F, byte(id>>8), byte(id), 0x00)
	_, sessionErr := c.routeRequest(route, 0x10, 0x01)
	return errors.Join(controlErr, sessionErr)
}

// routeRequest sends one UDS request to route and returns its positive reply after the service byte.
func (c *Client) routeRequest(route Route, payload ...byte) ([]byte, error) {
	var init, rx string
	if route.Gateway {
		// Extended-address flow control must include the target address.
		init = fmt.Sprintf("ATSH750;ATCEA%02[1]X;ATCER%02[1]X;ATCRA758;ATFCSH750;ATFCSD%02[1]X300000;ATFCSM1;", route.Target)
		rx = "758"
	} else {
		init = fmt.Sprintf("ATCEA;ATCER;ATFCSM0;ATCRA%03[1]X;ATSH%03[2]X;", route.Request+8, route.Request)
		rx = fmt.Sprintf("%03X", route.Request+8)
	}
	request := fmt.Appendf(nil, `{"cmd":"%X","init":%q,"type":"specific"}`, payload, init)
	var reply struct{ Raw string }
	err := c.call(http.MethodPost, "/api/autopid/test", request, &reply)
	if c.Log != nil {
		c.Log(string(request), reply.Raw, err)
	}
	if err != nil {
		return nil, err
	}
	data, err := isoTPPayload(reply.Raw, rx, route)
	if err != nil {
		return nil, err
	}
	if len(data) >= 3 && data[0] == 0x7F && data[1] == payload[0] {
		return nil, MainBodyNRC(data[2])
	}
	if len(data) == 0 || data[0] != payload[0]+0x40 {
		return nil, fmt.Errorf("unexpected reply from %s to service 0x%02X", route, payload[0])
	}
	switch payload[0] {
	case 0x10:
		if len(data) < 2 || data[1] != payload[1] {
			return nil, fmt.Errorf("unconfirmed diagnostic session from %s", route)
		}
	case 0x2E:
		if len(data) != 3 || !bytes.Equal(data[1:], payload[1:3]) {
			return nil, fmt.Errorf("wrong setting acknowledgement from %s", route)
		}
	}
	return data[1:], nil
}

// isoTPPayload reassembles the reply frames WiCAN prints with headers on.
// shortcut: consecutive-frame sequence numbers are not checked; the length check catches a dropped frame.
func isoTPPayload(raw, rx string, route Route) ([]byte, error) {
	var payload []byte
	total := -1
	for _, line := range strings.FieldsFunc(raw, func(r rune) bool { return r == '\r' || r == '\n' }) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != rx {
			continue
		}
		frame, err := hex.DecodeString(strings.Join(fields[1:], ""))
		if err != nil {
			return nil, fmt.Errorf("invalid reply frame %q", line)
		}
		if route.Gateway {
			if len(frame) == 0 || frame[0] != route.Target {
				continue
			}
			frame = frame[1:]
		}
		if len(frame) == 0 {
			continue
		}
		switch frame[0] >> 4 {
		case 0:
			n := int(frame[0] & 0x0F)
			if n == 0 || n >= len(frame) {
				return nil, fmt.Errorf("invalid single frame %q", line)
			}
			if n == 3 && frame[1] == 0x7F && frame[3] == 0x78 {
				continue // response pending
			}
			return frame[1 : 1+n], nil
		case 1:
			if len(frame) < 2 {
				return nil, fmt.Errorf("invalid first frame %q", line)
			}
			total = int(frame[0]&0x0F)<<8 | int(frame[1])
			payload = append(payload[:0], frame[2:]...)
		case 2:
			if total >= 0 {
				payload = append(payload, frame[1:]...)
			}
		}
		if total >= 0 && len(payload) >= total {
			return payload[:total], nil
		}
	}
	if total >= 0 {
		return nil, fmt.Errorf("%w: received %d of %d bytes", ErrMainBodySegmented, len(payload), total)
	}
	return nil, diag.ErrNoReply
}

func mainBodyRawPayload(raw string) string {
	var frames []string
	for _, line := range strings.FieldsFunc(raw, func(r rune) bool { return r == '\r' || r == '\n' }) {
		fields := strings.Fields(line)
		if len(fields) > 1 && fields[0] == "758" {
			frames = append(frames, fields[1:]...)
		}
	}
	if len(frames) != 0 {
		return strings.Join(frames, " ")
	}
	return raw
}

func parseMainBodyReply(service byte, identifier []byte, response string) ([]byte, error) {
	frame, err := hex.DecodeString(strings.Join(strings.Fields(response), ""))
	if err != nil || len(frame) < 4 || frame[0] != 0x40 {
		return nil, fmt.Errorf("invalid Main Body reply for %02X %X", service, identifier)
	}
	prefix := append([]byte{service + 0x40}, identifier...)
	if service == 0x22 && frame[1]&0xF0 == 0x10 && bytes.HasPrefix(frame[3:], prefix) {
		total := int(frame[1]&0x0F)<<8 | int(frame[2])
		if total > 6 {
			want := total - len(prefix)
			data := bytes.Clone(frame[3+len(prefix) : min(8, len(frame))])
			sequence := byte(1)
			for offset := 8; offset < len(frame) && len(data) < want; offset += 8 {
				next := frame[offset:min(offset+8, len(frame))]
				if len(next) < 3 || next[0] != 0x40 || next[1] != 0x20|sequence {
					return nil, fmt.Errorf("invalid Main Body ISO-TP continuation %X for %02X %X", sequence, service, identifier)
				}
				data = append(data, next[2:]...)
				sequence = (sequence + 1) & 0x0F
			}
			if len(data) >= want {
				return data[:want], nil
			}
			return nil, fmt.Errorf("%w: received %d of %d data bytes", ErrMainBodySegmented, len(data), want)
		}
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

// diagnosticAllowed admits the reads diag.Session makes plus one write: clearing trouble codes
// (mode 04, UDS 0x14 all groups), which MacStream sends only after its confirmation sheet.
func diagnosticAllowed(address uint32, data []byte) bool {
	if address == 0x7E0 {
		return len(data) == 2 && (data[0] == 0x01 || data[0] == 0x06 || (data[0] == 0x09 && (data[1] == 0x02 || data[1] == 0x04 || data[1] == 0x06))) ||
			len(data) == 1 && (data[0] == 0x03 || data[0] == 0x07 || data[0] == 0x0A || data[0] == 0x04)
	}
	switch address {
	case 0x780, 0x7B0, 0x7C0, 0x7D2:
		return bytes.Equal(data, []byte{0x19, 0x02, 0xFF}) || bytes.Equal(data, []byte{0x14, 0xFF, 0xFF, 0xFF})
	}
	return false
}
