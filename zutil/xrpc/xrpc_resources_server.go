//go:build server && !js

package xrpc

import (
	"github.com/torlangballe/zed/zutil/zhttp"
	"github.com/torlangballe/zed/zutil/zlog"
	"github.com/torlangballe/zed/zutil/zmap"
	"github.com/torlangballe/zed/zutil/znamedfuncs"
	"github.com/torlangballe/zed/zutil/zstr"
)

// This is functionality to set that a named resource has changed.
// A RPC function can query for changed resources, and its ClientID is stored so as to
// not report is as changed to that client until updated again.

type Resources struct {
	updatedResourcesSentToClient zmap.LockMap[string, []string]
}

type XRPCResourceCalls struct {
	Resources *Resources
}

var (
	MainResources     = new(Resources)
	MainResourceCalls = &XRPCResourceCalls{Resources: MainResources}
)

func InitResources(executor *znamedfuncs.Executor) {
	executor.Register(MainResourceCalls)
}

// GetUpdatedResourcesAndSetSent is called from clients (often browsers) to ask for updated resource-ids
// The client id is stored as it having checked them out for that given update.
func (rc *XRPCResourceCalls) GetUpdatedResourcesAndSetSent(ci *znamedfuncs.ClientInfo, a struct{}, reply *[]string) error {
	*reply = []string{}
	rc.Resources.updatedResourcesSentToClient.ForEach(func(res string, c []string) bool {
		if !zstr.StringsContain(c, ci.ClientID) {
			*reply = append(*reply, res)
			c = append(c, ci.ClientID)
			rc.Resources.updatedResourcesSentToClient.Set(res, c)
		}
		return true
	})
	return nil
}

func (r *Resources) SetResourceUpdated(resID, byClientID string) {
	var c []string
	if byClientID != "" {
		c = []string{byClientID}
	}
	// fmt.Println("SetResourceUpdated:", resID, byClientID) //, "\n", zlog.GetCallingStackString())
	r.updatedResourcesSentToClient.Set(resID, c)
}

// SetResourceUpdatedmarks a given resource as changed. If a client id is given, that client is NOT
// informed the resource changed (presumably because it caused the change).
func SetResourceUpdated(resID, byClientID string) {
	MainResources.SetResourceUpdated(resID, byClientID)
}

// ClearResourceID clears changed status for a resource
func (r *Resources) ClearResourceID(resID string) {
	r.updatedResourcesSentToClient.Remove(resID)
}

// SetClientKnowsResourceUpdated sets that a given client now knows resource updated
func (r *Resources) SetClientKnowsResourceUpdated(resID, clientID string) {
	// zlog.Info("SetClientKnowsResourceUpdated:", resID, clientID) //, "\n", zlog.GetCallingStackString())
	c, _ := r.updatedResourcesSentToClient.Get(resID)
	zstr.AddToSet(&c, clientID)
	r.updatedResourcesSentToClient.Set(resID, c)
}

// SetResourceUpdatedFromClient is called from client to say it knows of update
func (r *XRPCResourceCalls) SetResourceUpdatedFromClient(ci *znamedfuncs.ClientInfo, resID string) error {
	// fmt.Println("SetResourceUpdatedFromClient:", *resID)
	r.Resources.SetResourceUpdated(resID, ci.ClientID)
	return nil
}

// GetURL is a convenience function to get the contents of a url via the server.
func (*XRPCResourceCalls) GetURL(surl string, reply *[]byte) error {
	params := zhttp.MakeParameters()
	// params.PrintBody = true
	// params.Headers["User-Agent"] = "Mozilla"
	// zlog.Info("URL: '" + surl + "'")
	_, err := zhttp.Get(surl, params, reply)
	zlog.OnError(err, surl)
	return err
}
