package functions

import (
	"context"
	"encoding/json"
	"io"
	"payment_service/api"
	"payment_service/helpers"
	"payment_service/logging"
	"payment_service/structs/requests"
	"payment_service/structs/responses"
	"strings"

	beego "github.com/beego/beego/v2/server/web"
)

// containsIgnoreCase checks if substr is in s, case-insensitive.
func containsIgnoreCase(s, substr string) bool {
	return len(s) >= len(substr) &&
		strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

// GetUser fetches the user from the customer management service. IDs are
// forwarded only when the customer service host is on INTERNAL_TRACE_HOSTS.
// No request bodies, response payloads or personal data are logged.
func GetUser(ctx context.Context, c *beego.Controller, req requests.GetUserRequest) (responses.UserResponseDTO, error) {
	host, _ := beego.AppConfig.String("customerBaseUrl")

	logging.For(ctx).Info("Fetching user", "user_id", req.UserId)

	request := api.NewRequest(
		host,
		"/v1/users/"+req.UserId,
		api.GET)

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	callCtx, cancel := helpers.OutboundCallCtx(ctx)
	defer cancel()
	res, err := client.SendRequestWithContext(callCtx)
	if err != nil {
		logging.For(ctx).Error("Client error fetching user", "user_id", req.UserId, "error", err.Error())
		c.Data["json"] = err.Error()
		return responses.UserResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
		return responses.UserResponseDTO{}, err
	}

	var data responses.UserResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	logging.For(ctx).Info("User fetch completed", "user_id", req.UserId, "status_code", data.StatusCode)

	return data, nil
}

// GetCustomer fetches the customer from the customer management service.
// IDs are forwarded only when the customer service host is on
// INTERNAL_TRACE_HOSTS. No request bodies, response payloads or personal
// data are logged.
func GetCustomer(ctx context.Context, c *beego.Controller, req requests.GetCustomerRequest) (responses.CustomerResponseDTO, error) {
	host, _ := beego.AppConfig.String("customerBaseUrl")

	logging.For(ctx).Info("Fetching customer", "customer_id", req.CustomerId)

	request := api.NewRequest(
		host,
		"/v1/customers/"+req.CustomerId,
		api.GET)

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	callCtx, cancel := helpers.OutboundCallCtx(ctx)
	defer cancel()
	res, err := client.SendRequestWithContext(callCtx)
	if err != nil {
		logging.For(ctx).Error("Client error fetching customer", "customer_id", req.CustomerId, "error", err.Error())
		c.Data["json"] = err.Error()
		return responses.CustomerResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
		return responses.CustomerResponseDTO{}, err
	}

	var data responses.CustomerResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	logging.For(ctx).Info("Customer fetch completed", "customer_id", req.CustomerId, "status_code", data.StatusCode)

	return data, nil
}
