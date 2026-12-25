package monitoring

import (
	"fmt"
	"net"
	"strings"
	"time"
)

// FTP pasif minimal untuk unduh 1 file backup RouterOS (keputusan Bab 8:
// stdlib net, tanpa library). Urutan: login, PASV, RETR, QUIT.
type FTPClient struct {
	Host     string
	Port     int
	User     string
	Password string
	Timeout  time.Duration
}

// Download mengunduh remotePath; mengembalikan isi file atau error.
func (f *FTPClient) Download(remotePath string) ([]byte, error) {
	timeout := f.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(f.Host, fmt.Sprint(f.Port)), timeout)
	if err != nil {
		return nil, fmt.Errorf("ftp dial: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	ftp := &ftpConn{conn: conn}
	code, msg, err := ftp.readReply()
	if err != nil || code != 220 {
		return nil, fmt.Errorf("ftp banner: %d %s", code, msg)
	}
	if code, msg, err := ftp.command("USER " + f.User); err != nil || code != 230 {
		if code == 331 {
			code2, msg2, err2 := ftp.command("PASS " + f.Password)
			if err2 != nil || code2 != 230 {
				return nil, fmt.Errorf("ftp login ditolak: %d %s", code2, msg2)
			}
		} else {
			return nil, fmt.Errorf("ftp user: %d %s", code, msg)
		}
	}
	// PASV: parse a1,a2,a3,a4,p1,p2 dari respons 227.
	code, msg, err = ftp.command("PASV")
	if err != nil || code != 227 {
		return nil, fmt.Errorf("ftp pasv: %d %s", code, msg)
	}
	dataHost, dataPort, err := parsePASV(msg)
	if err != nil {
		return nil, err
	}
	dconn, err := net.DialTimeout("tcp", net.JoinHostPort(dataHost, fmt.Sprint(dataPort)), timeout)
	if err != nil {
		return nil, fmt.Errorf("ftp data dial: %w", err)
	}
	defer dconn.Close()
	_ = dconn.SetDeadline(time.Now().Add(timeout))
	code, msg, err = ftp.command("RETR " + remotePath)
	if err != nil || (code != 150 && code != 125) {
		return nil, fmt.Errorf("ftp retr: %d %s", code, msg)
	}
	buf := make([]byte, 0, 64*1024)
	chunk := make([]byte, 32*1024)
	for {
		n, err := dconn.Read(chunk)
		buf = append(buf, chunk[:n]...)
		if err != nil {
			break
		}
	}
	dconn.Close()
	code, _, rerr := ftp.readReply()
	if rerr != nil || code != 226 {
		return nil, fmt.Errorf("ftp transfer tidak selesai")
	}
	_, _, _ = ftp.command("QUIT")
	return buf, nil
}

// Delete menghapus file remote sesudah unduh (kontrak backup §12.11).
func (f *FTPClient) Delete(remotePath string) error {
	timeout := f.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(f.Host, fmt.Sprint(f.Port)), timeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	ftp := &ftpConn{conn: conn}
	if _, _, err := ftp.readReply(); err != nil {
		return err
	}
	code, msg, err := ftp.command("USER " + f.User)
	if err != nil || (code != 230 && code != 331) {
		return fmt.Errorf("ftp user: %d %s", code, msg)
	}
	code, msg, err = ftp.command("PASS " + f.Password)
	if err != nil || code != 230 {
		return fmt.Errorf("ftp pass: %d %s", code, msg)
	}
	code, msg, err = ftp.command("DELE " + remotePath)
	if err != nil || code != 250 {
		return fmt.Errorf("ftp dele: %d %s", code, msg)
	}
	_, _, _ = ftp.command("QUIT")
	return nil
}

func parsePASV(reply string) (string, int, error) {
	i := strings.LastIndex(reply, "(")
	j := strings.LastIndex(reply, ")")
	if i < 0 || j <= i {
		return "", 0, fmt.Errorf("respons PASV tidak terbaca: %q", reply)
	}
	parts := strings.Split(reply[i+1:j], ",")
	if len(parts) != 6 {
		return "", 0, fmt.Errorf("PASV tidak sesuai format: %q", reply)
	}
	n := func(s string) int {
		x := 0
		for _, c := range strings.TrimSpace(s) {
			if c < '0' || c > '9' {
				return 0
			}
			x = x*10 + int(c-'0')
		}
		return x
	}
	host := fmt.Sprintf("%d.%d.%d.%d", n(parts[0]), n(parts[1]), n(parts[2]), n(parts[3]))
	port := n(parts[4])*256 + n(parts[5])
	if port <= 0 {
		return "", 0, fmt.Errorf("port PASV tidak valid")
	}
	return host, port, nil
}

// ftpConn pembaca sederhana per baris respons FTP.
type ftpConn struct {
	conn net.Conn
	buf  []byte
}

func (f *ftpConn) readLine() (string, error) {
	for {
		if i := indexOfByte(f.buf, '\n'); i >= 0 {
			line := strings.TrimRight(string(f.buf[:i]), "\r")
			f.buf = f.buf[i+1:]
			return line, nil
		}
		chunk := make([]byte, 4096)
		n, err := f.conn.Read(chunk)
		f.buf = append(f.buf, chunk[:n]...)
		if err != nil {
			return "", err
		}
	}
}

func indexOfByte(b []byte, c byte) int {
	for i := range b {
		if b[i] == c {
			return i
		}
	}
	return -1
}

func (f *ftpConn) readReply() (int, string, error) {
	line, err := f.readLine()
	if err != nil {
		return 0, "", err
	}
	if len(line) >= 4 && line[3] == '-' {
		// Multi-baris: baca sampai baris prefiks sama diakhiri spasi.
		prefix := line[:3] + " "
		for {
			l, err := f.readLine()
			if err != nil {
				return 0, "", err
			}
			if strings.HasPrefix(l, prefix) {
				break
			}
		}
	}
	code := 0
	if len(line) >= 3 {
		code = int(line[0]-'0')*100 + int(line[1]-'0')*10 + int(line[2]-'0')
	}
	return code, line, nil
}

func (f *ftpConn) command(cmd string) (int, string, error) {
	if _, err := f.conn.Write([]byte(cmd + "\r\n")); err != nil {
		return 0, "", err
	}
	return f.readReply()
}
