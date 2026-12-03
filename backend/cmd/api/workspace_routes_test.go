package apiapp

import (
 "net/http/httptest"
 "os"
 "path/filepath"
 "testing"
)

func TestWorkspaceRecordRoutesPreserveBundles(t *testing.T) {
 dir:=t.TempDir()
 if err:=os.Mkdir(filepath.Join(dir,"assets"),0700);err!=nil {t.Fatal(err)}
 for name,body:=range map[string]string{"index.html":"<html>workspace</html>","assets/index-test.js":"console.log('bundle')"} {if err:=os.WriteFile(filepath.Join(dir,name),[]byte(body),0600);err!=nil {t.Fatal(err)}}
 t.Setenv("WEB_DIST_DIR",dir);t.Setenv("PORTAL_DIST_DIR","")
 handler:=NewHandler(nil)
 for path,want:=range map[string]string{"/":"<html>workspace</html>","/assets/11111111-1111-1111-1111-111111111111":"<html>workspace</html>","/assets/11111111-1111-1111-1111-111111111111/edit":"<html>workspace</html>","/assets/index-test.js":"console.log('bundle')"} {t.Run(path,func(t *testing.T){response:=httptest.NewRecorder();handler.ServeHTTP(response,httptest.NewRequest("GET",path,nil));if response.Code!=200||response.Body.String()!=want {t.Fatalf("status=%d body=%q",response.Code,response.Body.String())}})}
}
