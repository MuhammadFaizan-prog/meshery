package design

import (
	"net/http"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/meshery/meshery/mesheryctl/pkg/utils"
	meshkiterrors "github.com/meshery/meshkit/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An ID-shaped target is neither a file nor a URL, so a lookup that fails must
// be reported as it is rather than as an invalid file path.
func TestDeleteReportsFailedIDLookup(t *testing.T) {
	testContext := utils.InitTestEnvironment(t)
	t.Cleanup(func() {
		utils.StopMockery(t)
		utils.ResetCommandFlags(DesignCmd, t)
		resetVariables()
	})
	_ = utils.SetupMeshkitLoggerTesting(t, false)
	utils.TokenFlag = utils.GetToken(t)

	const (
		designID = "33dd38b0-073c-4839-b86e-11ce87fc76d5"
		timeout  = `{"code":"meshery-server-1089","severity":2,"short_description":["remote provider responded with HTTP 504 Gateway Timeout"],"long_description":["Status Code: 504"],"probable_cause":[""],"suggested_remediation":[""]}`
	)
	listURL := testContext.BaseURL + "/api/pattern?pagesize=10000"
	byIDURL := testContext.BaseURL + "/api/pattern/" + designID
	undeployURL := testContext.BaseURL + "/api/pattern/deploy"

	for _, tc := range []struct {
		name   string
		target string
	}{
		{name: "given an ID prefix and a failing design list", target: "33dd38b0"},
		{name: "given a full ID and a failing lookup", target: designID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			httpmock.Reset()
			httpmock.RegisterResponder(http.MethodGet, listURL, httpmock.NewStringResponder(http.StatusInternalServerError, timeout))
			httpmock.RegisterResponder(http.MethodGet, byIDURL, httpmock.NewStringResponder(http.StatusGatewayTimeout, timeout))
			httpmock.RegisterResponder(http.MethodDelete, byIDURL, httpmock.NewStringResponder(http.StatusOK, "{}"))
			httpmock.RegisterResponder(http.MethodDelete, undeployURL, httpmock.NewStringResponder(http.StatusOK, "{}"))

			DesignCmd.SetArgs([]string{"delete", tc.target})
			err := DesignCmd.Execute()
			require.Error(t, err)
			assert.Equal(t, ErrDeleteDesignCode, meshkiterrors.GetCode(err))
			assert.NotEqual(t, utils.ErrFileReadCode, meshkiterrors.GetCode(err))
			assert.Zero(t, httpmock.GetCallCountInfo()["DELETE "+byIDURL])
			assert.Zero(t, httpmock.GetCallCountInfo()["DELETE "+undeployURL])
		})
	}
}
