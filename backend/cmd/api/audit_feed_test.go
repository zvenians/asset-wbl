package apiapp

import (
 "encoding/json"
 "strings"
 "testing"
)

func TestAuditRedactionPreservesDiffs(t *testing.T){
 value:=map[string]any{"before":map[string]any{"condition":"baik","password":"do-not-leak"},"after":map[string]any{"condition":"rusak","nested":[]any{map[string]any{"access_token":"hidden","url":"https://test.invalid?signature=secret"}}}}
 encoded,err:=json.Marshal(redactAudit(value));if err!=nil{t.Fatal(err)};text:=string(encoded)
 for _,forbidden:=range []string{"do-not-leak","hidden","signature=secret"}{if strings.Contains(text,forbidden){t.Fatal("audit contains sensitive value",forbidden)}}
 if !strings.Contains(text,"baik")||!strings.Contains(text,"rusak"){t.Fatal("audit lost business diff")}
}
