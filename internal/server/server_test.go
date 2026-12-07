package server
import("bufio";"context";"net";"testing";"github.com/nikhilpatidar/kvlog/internal/store")
func TestTCP(t *testing.T){st,e:=store.Open(t.TempDir(),store.Options{});if e!=nil{t.Fatal(e)};defer st.Close();s,e:=New("127.0.0.1:0",st);if e!=nil{t.Fatal(e)};go s.Serve();defer s.Shutdown(context.Background());c,e:=net.Dial("tcp",s.Addr());if e!=nil{t.Fatal(e)};defer c.Close();fmtLine:=func(x string)string{c.Write([]byte(x+"\n"));r:=bufio.NewReader(c);b,_:=r.ReadString('\n');return b};if x:=fmtLine("PING");x!="+PONG\n"{t.Fatal(x)};if x:=fmtLine("SET a b");x!="+OK\n"{t.Fatal(x)}}
