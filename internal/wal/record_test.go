package wal
import("testing";"time")
func TestRoundTrip(t *testing.T){cases:=[]Record{{Type:TypePut,Key:nil,Value:nil},{Type:TypePut,Key:[]byte("a"),Value:[]byte("b"),TTL:time.Second,CreatedAt:3},{Type:TypeDelete,Key:[]byte("x")}};for _,want:=range cases{b,e:=AppendRecord(nil,want);if e!=nil{t.Fatal(e)};got,n,e:=Decode(b);if e!=nil||n!=len(b)||got.Type!=want.Type||string(got.Key)!=string(want.Key)||string(got.Value)!=string(want.Value){t.Fatalf("got %#v n=%d e=%v",got,n,e)}}}
func TestBadCRC(t *testing.T){b,_:=AppendRecord(nil,Record{Type:TypePut,Key:[]byte("x")});b[len(b)-1]^=1;if _,_,e:=Decode(b);e!=ErrCorrupt{t.Fatal(e)}}
func FuzzDecode(f *testing.F){b,_:=AppendRecord(nil,Record{Type:TypePut,Key:[]byte("seed")});f.Add(b);f.Fuzz(func(t *testing.T,b []byte){_,_,_=Decode(b)})}
