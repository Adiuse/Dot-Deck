package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const lowPath = "/c/00000000-0000-4000-8000-000000000001"

func TestLowRAMLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name               string
		send, success      bool
		state              string
		open, close, click int
	}{
		{"read", false, true, "temporary_closed", 1, 1, 0},
		{"hydration", false, true, "temporary_closed", 1, 1, 0},
		{"existing", false, true, "existing_open", 0, 0, 0},
		{"duplicate", false, false, "", 0, 0, 0},
		{"temporary", false, false, "", 0, 0, 0},
		{"send", true, true, "temporary_closed", 1, 1, 1},
		{"busy", true, false, "", 1, 1, 0},
		{"draft", false, true, "temporary_left_open", 1, 0, 0},
		{"attachment", false, true, "temporary_left_open", 1, 0, 0},
		{"unknown", true, false, "", 1, 0, 1},
		{"redirect", true, false, "", 1, 0, 0},
		{"reused", false, true, "existing_open", 1, 0, 0},
		{"closefail", true, true, "temporary_left_open", 1, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			wrapper := filepath.Join(dir, "browser-hand")
			script := `#!/usr/bin/env python3
import sys,json,pathlib
base=pathlib.Path(__file__).parent
mode=(base/'mode').read_text()
state=base/'calls'
calls=state.read_text().splitlines() if state.exists() else []
op=sys.argv[2]; path='/c/00000000-0000-4000-8000-000000000001';url='https://chatgpt.com'+path
assert sys.argv[1]=='profile-1' and '--focus' not in sys.argv and '--include-user-tabs' not in sys.argv
def log(v):state.write_text('\n'.join(calls+[v])+'\n')
def target(i,u=url):return {'id':'tab-'+str(i),'title':'Chat','url':u}
if op=='tabs':
    log('tabs')
    t=[]
    if mode=='existing':t=[target(7)]
    if mode=='duplicate':t=[target(7),target(8)]
    if mode=='temporary':t=[target(7,url+'?temporary-chat=true')]
    if (base/'open').exists():t=[target(9)]
    print(json.dumps({'success':True,'tabs':t}))
elif op=='open':
    assert sys.argv[sys.argv.index('--url')+1]==url
    name=sys.argv[sys.argv.index('--page-name')+1];assert name.startswith('dotdeck-low-')
    log('open');(base/'open').touch()
    print(json.dumps({'success':True,'target':target(9,'https://chatgpt.com/' if mode=='redirect' else url),'pageName':name,'created':mode!='reused','reusedExistingTab':mode=='reused'}))
elif op=='close':
    assert sys.argv[sys.argv.index('--target-id')+1]=='tab-9'
    log('close')
    if mode=='closefail':sys.exit(1)
    (base/'open').unlink()
    print(json.dumps({'success':True,'closed':True,'targetId':'tab-9','url':url}))
elif op=='evaluate':
    assert sys.argv[sys.argv.index('--target-id')+1]==('tab-7' if mode=='existing' else 'tab-9')
    code=sys.argv[sys.argv.index('--code')+1]
    assert 'location.pathname!==path' in code and 'location.origin' in code
    if 'document.execCommand' in code:log('entry');result='typed'
    elif 'b.click()' in code:
        log('click')
        if mode=='unknown':sys.exit(1)
        (base/'clicked').touch();result='clicked'
    else:
        log('read')
        result={'path':path,'title':'Saved','composer':True,'draft':'unsent' if mode=='draft' else '', 'busy':mode=='busy','hasAttachment':mode=='attachment','messages':[{'id':'prior','text':'prior','self':True}]+([{'id':'new','text':'message','self':True}] if (base/'clicked').exists() else [])}
        if mode=='hydration' and calls.count('read')<2:result['messages']=[];result['pendingRows']=6
    print(json.dumps({'success':True,'result':result}))
else:raise RuntimeError(op)
`
			if err := os.WriteFile(wrapper, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "mode"), []byte(tc.name), 0600); err != nil {
				t.Fatal(err)
			}
			a := newReal(wrapper)
			q := Request{Profile: "profile-1", Path: lowPath, LowRAM: true}
			var c Chat
			var err error
			if tc.send {
				q.Text = "message"
				c, err = a.Send(context.Background(), q)
			} else {
				c, err = a.Read(context.Background(), q)
			}
			if (err == nil) != tc.success {
				t.Fatalf("err=%v success=%v", err, tc.success)
			}
			if tc.success && c.TabState != tc.state {
				t.Fatalf("state=%s want=%s", c.TabState, tc.state)
			}
			b, _ := os.ReadFile(filepath.Join(dir, "calls"))
			counts := map[string]int{}
			for _, v := range strings.Fields(string(b)) {
				counts[v]++
			}
			if counts["open"] != tc.open || counts["close"] != tc.close || counts["click"] != tc.click {
				t.Fatalf("calls=%s", b)
			}
		})
	}
}
func TestLowRAMRequestBoundaries(t *testing.T) {
	a := appTest()
	for _, tc := range []struct {
		path   string
		low    bool
		origin string
		want   int
	}{
		{lowPath, true, "http://127.0.0.1:18800", 200},
		{"/dots/demo-profile-1", true, "http://127.0.0.1:18800", 400},
		{lowPath + "?temporary-chat=true", true, "http://127.0.0.1:18800", 400},
		{lowPath, false, "http://127.0.0.1:18800", 400},
		{lowPath, true, "https://evil.test", 403},
	} {
		b, _ := json.Marshal(Request{Profile: "profile-1", Path: tc.path, LowRAM: tc.low})
		w := req(a, "POST", "/api/low/read", "127.0.0.1:18800", "127.0.0.1:1234", tc.origin, "", "1", b)
		if w.Code != tc.want {
			t.Fatalf("got %d want %d %s", w.Code, tc.want, w.Body.String())
		}
	}
	w := req(a, "GET", "/api/low/read", "127.0.0.1:18800", "127.0.0.1:1234", "", "", "1", nil)
	if w.Code != 405 {
		t.Fatal(w.Code)
	}
}
