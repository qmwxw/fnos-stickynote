package handler

import (
 "bytes"
 "crypto/subtle"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "encoding/base64"
 "mime/multipart"
 "path/filepath"
 "io"
 "html"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "strconv"
 "strings"

 "github.com/gin-gonic/gin"
 "stickynote/model"
)

type mcpRequest struct {
 JSONRPC string `json:"jsonrpc"`
 ID json.RawMessage `json:"id"`
 Method string `json:"method"`
 Params json.RawMessage `json:"params"`
}

func MCP(c *gin.Context) {
 c.Header("Cache-Control", "no-store")
 uid, write, ok := mcpAuthorize(c.GetHeader("Authorization"))
 if !ok {
  c.Header("WWW-Authenticate", "Bearer")
  c.Status(http.StatusUnauthorized); return
 }
 if c.GetHeader("Origin")!="" { c.Status(http.StatusForbidden); return }
 user, err := model.GetUserByID(uid)
 if err!=nil || user==nil || user.Status=="disabled" { c.Status(http.StatusForbidden); return }
 var req mcpRequest
 if err:=c.ShouldBindJSON(&req); err!=nil || req.JSONRPC!="2.0" {
  c.JSON(400,gin.H{"jsonrpc":"2.0","id":nil,"error":gin.H{"code":-32600,"message":"Invalid request"}}); return
 }
 if len(req.ID)==0 { c.Status(202); return }
 reply:=func(result any){ c.JSON(200,gin.H{"jsonrpc":"2.0","id":req.ID,"result":result}) }
 fail:=func(code int,msg string){ c.JSON(200,gin.H{"jsonrpc":"2.0","id":req.ID,"error":gin.H{"code":code,"message":msg}}) }
 str:=gin.H{"type":"string"}
 integer:=gin.H{"type":"integer","minimum":1}
 tool:=func(name,desc string,props gin.H,required []string) gin.H {
  if required==nil { required=[]string{} }
  return gin.H{"name":name,"description":desc,"inputSchema":gin.H{"type":"object","properties":props,"required":required,"additionalProperties":false}}
 }
 tools:=[]gin.H{
  tool("note_list","List visible notes",gin.H{"page":integer,"page_size":integer},nil),
  tool("note_search","Search visible notes",gin.H{"q":str,"page":integer,"page_size":integer},[]string{"q"}),
  tool("note_get","Read a note",gin.H{"id":integer},[]string{"id"}),
  tool("folder_list","List folders",gin.H{},nil),
  tool("attachment_download","Download an owned attachment as base64, maximum 8 MiB",gin.H{"filename":str},[]string{"filename"}),
  tool("attachment_list","List files owned by the configured account",gin.H{},nil),
  tool("tag_list","List tags",gin.H{},nil),
 }
 if write { tools=append(tools,
  tool("attachment_link","Append an owned attachment link to a note using its current version",gin.H{"id":integer,"version":integer,"filename":str,"label":str},[]string{"id","version","filename","label"}),
  tool("attachment_upload","Upload a file (base64, maximum 8 MiB); returns a link for note content",gin.H{"filename":str,"data":str},[]string{"filename","data"}),
  tool("note_create","Create a note with HTML content",gin.H{"title":str,"content":str,"tags":str,"folder_id":integer},[]string{"title"}),
  tool("note_update","Replace note content using current version",gin.H{"id":integer,"title":str,"content":str,"tags":str,"version":integer},[]string{"id","title","content","tags","version"}),
  tool("note_append","Append plain text without replacing existing content; requires current version",gin.H{"id":integer,"text":str,"version":integer},[]string{"id","text","version"}),
  tool("note_trash","Move note to trash",gin.H{"id":integer},[]string{"id"}),
  tool("note_restore","Restore note from trash",gin.H{"id":integer},[]string{"id"}))
 }
 switch req.Method {
 case "initialize":
  var p struct{ProtocolVersion string `json:"protocolVersion"`}
  _=json.Unmarshal(req.Params,&p)
  version:="2025-03-26"
  if p.ProtocolVersion=="2025-06-18" || p.ProtocolVersion=="2025-11-25" {version=p.ProtocolVersion}
  reply(gin.H{"protocolVersion":version,"capabilities":gin.H{"tools":gin.H{}},"serverInfo":gin.H{"name":"stickynote-personal","version":"0.1.0"}})
 case "ping": reply(gin.H{})
 case "tools/list": reply(gin.H{"tools":tools})
 case "tools/call":
  var p struct{Name string `json:"name"`; Arguments map[string]json.RawMessage `json:"arguments"`}
  if json.Unmarshal(req.Params,&p)!=nil {fail(-32602,"Invalid arguments");return}
  if err:=validateMCPArguments(tools,p.Name,p.Arguments);err!="" {fail(-32602,err);return}
  var id int64
  _=json.Unmarshal(p.Arguments["id"],&id)
  var h gin.HandlerFunc
  method:="GET"
  q:=url.Values{}
  for _,k:=range []string{"q","page","page_size"} {
   if raw,ok:=p.Arguments[k];ok {var v string;if json.Unmarshal(raw,&v)!=nil {v=string(raw)};q.Set(k,v)}
  }
  if p.Name=="attachment_download" {
   var name string
   if json.Unmarshal(p.Arguments["filename"],&name)!=nil || name=="" || name=="." || name==".." || filepath.Base(name)!=name || strings.ContainsAny(name,"/\\\\") {fail(-32602,"Invalid filename");return}
   size,sha,owner,exists,err:=model.GetUploadMeta(name)
   if err!=nil || !exists || owner!=uid || size<0 || size>8<<20 {fail(-32602,"Attachment unavailable or exceeds 8 MiB");return}
   path:=filepath.Join(uploadDir,name)
   info,err:=os.Lstat(path)
   if err!=nil || !info.Mode().IsRegular() || info.Size()!=size {fail(-32603,"Attachment unavailable");return}
   f,err:=os.Open(path)
   if err!=nil {fail(-32603,"Attachment unavailable");return}
   defer f.Close()
   data,err:=io.ReadAll(io.LimitReader(f,(8<<20)+1))
   if err!=nil || int64(len(data))!=size {fail(-32603,"Attachment read failed");return}
   result,_:=json.Marshal(gin.H{"filename":name,"size":size,"sha256":sha,"data":base64.StdEncoding.EncodeToString(data)})
   reply(gin.H{"content":[]gin.H{{"type":"text","text":string(result)}}});return
  }
  if p.Name=="attachment_list" {
   names,err:=model.ListUploadsByUser(uid)
   if err!=nil {fail(-32603,"Unable to list attachments");return}
   files:=[]gin.H{}
   for _,name:=range names {size,sha,owner,exists,err:=model.GetUploadMeta(name);if err==nil && exists && owner==uid {files=append(files,gin.H{"filename":name,"url":"/uploads/"+name,"size":size,"sha256":sha})}}
   data,_:=json.Marshal(files)
   reply(gin.H{"content":[]gin.H{{"type":"text","text":string(data)}}});return
  }
  switch p.Name {
  case "note_list","note_search": h=ListNotes
  case "note_get": h=GetNote
  case "folder_list": h=ListFolders
  case "tag_list": h=GetAllTags
  case "attachment_upload": if write {h=Upload;method="POST"}
  case "note_create": if write {h=CreateNote;method="POST"}
  case "note_update":
   var version int64; _=json.Unmarshal(p.Arguments["version"],&version)
   if write && version>0 {h=UpdateNote;method="PUT"}
  case "note_append","attachment_link":
   var version int64; _=json.Unmarshal(p.Arguments["version"],&version)
   if write && version>0 {h=UpdateNote;method="PUT"}
  case "note_trash": if write {h=DeleteNote;method="DELETE"}
  case "note_restore": if write {h=RestoreNote;method="POST"}
  }
  if h==nil {fail(-32602,"Unknown or disabled tool, or invalid version");return}
  if strings.Contains("|note_get|note_update|note_append|attachment_link|note_trash|note_restore|","|"+p.Name+"|") && id<=0 {fail(-32602,"Positive note id required");return}
  if p.Name=="note_append" || p.Name=="attachment_link" {
   var version int64
   var addition string
   _=json.Unmarshal(p.Arguments["version"],&version)
   if p.Name=="attachment_link" {
    var name,label string
    _=json.Unmarshal(p.Arguments["filename"],&name)
    _=json.Unmarshal(p.Arguments["label"],&label)
    if name=="" || name=="." || name==".." || filepath.Base(name)!=name || strings.ContainsAny(name,"/\\\\") {fail(-32602,"Invalid filename");return}
    owner,err:=model.GetUploadOwner(name)
    if err!=nil || owner!=uid {fail(-32602,"Attachment unavailable");return}
    info,err:=os.Lstat(filepath.Join(uploadDir,name))
    if err!=nil || !info.Mode().IsRegular() {fail(-32602,"Attachment unavailable");return}
    addition="<a href=\"/uploads/"+html.EscapeString(url.PathEscape(name))+"\">"+html.EscapeString(label)+"</a>"
   } else {
    if json.Unmarshal(p.Arguments["text"],&addition)!=nil || strings.TrimSpace(addition)=="" {fail(-32602,"Nonempty text required");return}
    addition=strings.ReplaceAll(html.EscapeString(addition),"\n","<br>")
   }
   note,err:=model.GetNote(id,uid)
   if err!=nil || note==nil || note.IsEncrypted {fail(-32602,"Note unavailable or encrypted");return}
   locked,err:=model.FolderLockedForNote(id,uid,nil)
   if err!=nil || locked {fail(-32602,"Note unavailable or locked");return}
   if note.Version!=version {reply(gin.H{"content":[]gin.H{{"type":"text","text":"Version conflict: reload note before appending"}},"isError":true});return}
   p.Arguments=map[string]json.RawMessage{}
   for k,v:=range map[string]any{"title":note.Title,"tags":note.Tags,"version":version,"content":note.Content+"<p>"+addition+"</p>"} {
    p.Arguments[k],_=json.Marshal(v)
   }
  }
  delete(p.Arguments,"id")
  body,_:=json.Marshal(p.Arguments)
  // Reuse the existing handlers, including folder locks, sanitation, quotas and version checks.
  recorder:=httptest.NewRecorder()
  inner,_:=gin.CreateTestContext(recorder)
  inner.Request=c.Request.Clone(c.Request.Context())
  inner.Request.Method=method
  inner.Request.URL=&url.URL{Path:"/mcp",RawQuery:q.Encode()}
  inner.Request.Header=make(http.Header)
  inner.Request.Header.Set("Content-Type","application/json")
  inner.Request.Body=io.NopCloser(bytes.NewReader(body))
  inner.Request.ContentLength=int64(len(body))
  if p.Name=="attachment_upload" {
   var name,encoded string
   if json.Unmarshal(p.Arguments["filename"],&name)!=nil || json.Unmarshal(p.Arguments["data"],&encoded)!=nil || name=="" || filepath.Base(name)!=name || strings.ContainsAny(name,"\\\r\n") || len(encoded)>12<<20 {fail(-32602,"Invalid filename or file size");return}
   data,err:=base64.StdEncoding.DecodeString(encoded)
   if err!=nil || len(data)>8<<20 {fail(-32602,"Invalid base64 or file exceeds 8 MiB");return}
   var buf bytes.Buffer
   mw:=multipart.NewWriter(&buf)
   part,err:=mw.CreateFormFile("file",name)
   if err!=nil {fail(-32602,"Invalid filename");return}
   if _,err=part.Write(data);err!=nil {fail(-32603,"Unable to prepare upload");return}
   if err=mw.Close();err!=nil {fail(-32603,"Unable to prepare upload");return}
   inner.Request.Header.Set("Content-Type",mw.FormDataContentType())
   inner.Request.Body=io.NopCloser(&buf)
   inner.Request.ContentLength=int64(buf.Len())
   defer func(){if inner.Request.MultipartForm!=nil {_=inner.Request.MultipartForm.RemoveAll()}}()
  }
  inner.Params=gin.Params{{Key:"id",Value:strconv.FormatInt(id,10)}}
  inner.Set("userID",uid);inner.Set("username",user.Username);inner.Set("role",user.Role);inner.Set("tokenVersion",user.TokenVersion)
  h(inner)
  inner.Writer.WriteHeaderNow()
  reply(gin.H{"content":[]gin.H{{"type":"text","text":recorder.Body.String()}},"isError":recorder.Code>=400})
 default: fail(-32601,"Method not found")
 }
}

 // validateMCPArguments enforces the advertised schema before any handler is called.
 func validateMCPArguments(tools []gin.H, name string, args map[string]json.RawMessage) string {
  for _,tool:=range tools {
   if tool["name"]!=name {continue}
   schema:=tool["inputSchema"].(gin.H)
   props:=schema["properties"].(gin.H)
   for _,key:=range schema["required"].([]string) {
    if _,ok:=args[key];!ok {return "Missing required argument: "+key}
   }
   for key,raw:=range args {
    prop,ok:=props[key]
    if !ok {return "Unknown argument: "+key}
    if string(raw)=="null" {return "Null argument: "+key}
    switch prop.(gin.H)["type"] {
    case "string":
     var value string
     if json.Unmarshal(raw,&value)!=nil {return "Expected string: "+key}
    case "integer":
     var value int64
     if json.Unmarshal(raw,&value)!=nil || value<1 {return "Expected positive integer: "+key}
    }
   }
   return ""
  }
  return "Unknown or disabled tool"
 }

type mcpCredential struct {
 SHA256 string `json:"sha256"`
 UserID int64 `json:"user_id"`
 Write bool `json:"write"`
}

 // MCP_TOKENS_FILE is an operator-managed JSON array of hashed credentials.
 // When configured, it replaces the legacy environment token entirely.
 func mcpAuthorize(header string) (int64, bool, bool) {
  token,ok:=strings.CutPrefix(header,"Bearer ")
  if !ok || len(token)<32 || len(token)>512 {return 0,false,false}
  if path:=os.Getenv("MCP_TOKENS_FILE");path!="" {
   f,err:=os.Open(path)
   if err!=nil {return 0,false,false}
   defer f.Close()
   data,err:=io.ReadAll(io.LimitReader(f,(1<<20)+1))
   if err!=nil || len(data)>1<<20 {return 0,false,false}
   var credentials []mcpCredential
   if json.Unmarshal(data,&credentials)!=nil {return 0,false,false}
   digest:=sha256.Sum256([]byte(token))
   var uid int64
   var write bool
   matches:=0
   for _,credential:=range credentials {
    hash,err:=hex.DecodeString(credential.SHA256)
    if err!=nil || len(hash)!=32 || credential.UserID<=0 {return 0,false,false}
    if subtle.ConstantTimeCompare(digest[:],hash)==1 {
     matches++
     uid=credential.UserID
     write=credential.Write
    }
   }
   return uid,write,matches==1
  }
  legacy:=os.Getenv("MCP_TOKEN")
  uid,err:=strconv.ParseInt(os.Getenv("MCP_USER_ID"),10,64)
  if len(legacy)<32 || err!=nil || uid<=0 || subtle.ConstantTimeCompare([]byte(token),[]byte(legacy))!=1 {return 0,false,false}
  return uid,os.Getenv("MCP_ALLOW_WRITE")=="true",true
 }
