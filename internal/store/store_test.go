package store
import("testing";"time")
func TestPersistenceAndTTL(t *testing.T){d:=t.TempDir();s,e:=Open(d,Options{Fsync:FsyncAlways});if e!=nil{t.Fatal(e)};if e=s.Put([]byte("a"),[]byte("b"));e!=nil{t.Fatal(e)};s.Close();s,e=Open(d,Options{});if e!=nil{t.Fatal(e)};v,ok:=s.Get([]byte("a"));if !ok||string(v)!="b"{t.Fatal(v,ok)};s.Close()}
func TestCompact(t *testing.T){s,e:=Open(t.TempDir(),Options{});if e!=nil{t.Fatal(e)};defer s.Close();s.Put([]byte("a"),[]byte("b"));s.Delete([]byte("a"));if e=s.Compact();e!=nil{t.Fatal(e)}}
func TestInjectedTTL(t *testing.T){now:=time.Unix(0,0);s,e:=Open(t.TempDir(),Options{Clock:func()time.Time{return now}});if e!=nil{t.Fatal(e)};s.PutWithTTL([]byte("a"),[]byte("b"),time.Second);now=now.Add(2*time.Second);if _,ok:=s.Get([]byte("a"));ok{t.Fatal("not expired")};s.Close()}
