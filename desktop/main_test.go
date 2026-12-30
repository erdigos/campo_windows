package main
import("testing";"strings";"bytes")
type testPipe struct{bytes.Buffer}
func(p *testPipe)Close()error{return nil}
func TestCardIdentityAndReset(t *testing.T){
 e:=newEngine(t.TempDir());p:=&testPipe{};s:=&Session{input:p};e.proc=s;e.state.Status="ready"
 if err:=e.probe();err!=nil{t.Fatal(err)}
 if !strings.Contains(p.String(),"hf 14a reader --skip"){t.Fatal(p.String())}
 e.appendLine(s,"[+]  UID: \x1b[32m04 A1 B2 C3\x1b[0m")
 e.appendLine(s,"[+] SAK: 18 [2]")
 e.appendLine(s,"@@CAMPO_READY@@")
 if e.state.CardUID!="04A1B2C3"||e.state.CardSAK!="18"{t.Fatalf("bad identity %#v",e.state)}
 e.state.Audit="old table";e.state.AuditStatus="finished";epoch:=e.state.CardEpoch
 if err:=e.probe();err!=nil{t.Fatal(err)}
 e.appendLine(s,"[+] UID: 04 A1 B2 C3")
 e.appendLine(s,"[+] SAK: 18 [2]")
 e.appendLine(s,"@@CAMPO_READY@@")
 if e.state.Audit!="old table"||e.state.CardEpoch!=epoch{t.Fatal("same UID lost data")}
 if err:=e.probe();err!=nil{t.Fatal(err)}
 e.appendLine(s,"[+] UID: 12 34 56 78");e.appendLine(s,"[+] SAK: 08 [2]");e.appendLine(s,"@@CAMPO_READY@@")
 if e.state.Audit!=""||e.state.CardSAK!="08"||e.state.CardUID!="12345678"{t.Fatalf("different UID did not reset %#v",e.state)}
 e.state.Audit="another table";if err:=e.probe();err!=nil{t.Fatal(err)}
 e.appendLine(s,"[!] Card not found");e.appendLine(s,"@@CAMPO_READY@@")
 if e.state.CardUID!=""||e.state.Audit!=""{t.Fatal("absent card did not clear")}
 if e.state.Output!=""{t.Fatal("internal probe polluted console")}
}
func TestDirectedResult(t *testing.T){
 e:=newEngine(t.TempDir());s:=&Session{};e.proc=s;e.state.Status="ready";e.state.Busy=true;e.state.AuditStatus="running"
 e.state.Command="hf mf hardnested --blk 0 -a -k 112233445566 --tblk 144 --tb"
 e.appendLine(s,"[=] 20 | 300 | Brute force completed. Key found: \x1b[32m123456ABCDEF\x1b[0m | 0 | 0s")
 e.appendLine(s,"@@CAMPO_READY@@")
 if !strings.Contains(e.state.Audit,"33 | 144 | ------------ | 0 | 123456ABCDEF | 1"){t.Fatalf("bad targeted result %q",e.state.Audit)}
}
