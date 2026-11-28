package functions

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"payment_service/api"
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

func GetUser(ctx context.Context, c *beego.Controller, req requests.GetUserRequest) (responses.UserResponseDTO, error) {
	host, _ := beego.AppConfig.String("customerBaseUrl")

	log(ctx).Info("forwarding request to upstream",
		slog.String("action", "GetUser"),
	)

	request := api.NewRequest(
		host,
		"/v1/users/"+req.UserId,
		api.GET)

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	res, err := client.SendRequest(ctx)
	if err != nil {
		log(ctx).Error("upstream request failed")
		c.Data["json"] = err.Error()
		return responses.UserResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	// var dataOri responses.UserOriResponseDTO
	var data responses.UserResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	log(ctx).Info("upstream request completed",
		slog.Int("status_code", data.StatusCode),
	)

	return data, nil
}

func GetCustomer(ctx context.Context, c *beego.Controller, req requests.GetCustomerRequest) (responses.CustomerResponseDTO, error) {
	host, _ := beego.AppConfig.String("customerBaseUrl")

	log(ctx).Info("forwarding request to upstream",
		slog.String("action", "GetCustomer"),
	)

	request := api.NewRequest(
		host,
		"/v1/customers/"+req.CustomerId,
		api.GET)

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	res, err := client.SendRequest(ctx)
	if err != nil {
		log(ctx).Error("upstream request failed")
		c.Data["json"] = err.Error()
		return responses.CustomerResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	// var dataOri responses.UserOriResponseDTO
	var data responses.CustomerResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	log(ctx).Info("upstream request completed",
		slog.Int("status_code", data.StatusCode),
	)

	return data, nil
}

func GetOperator(ctx context.Context, c *beego.Controller, code string) (responses.CustomerResponseDTO, error) {
	host, _ := beego.AppConfig.String("customerBaseUrl")

	log(ctx).Info("forwarding request to upstream",
		slog.String("action", "GetOperator"),
	)

	request := api.NewRequest(
		host,
		"/v1/operators/"+code,
		api.GET)

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	res, err := client.SendRequest(ctx)
	if err != nil {
		log(ctx).Error("upstream request failed")
		c.Data["json"] = err.Error()
		return responses.CustomerResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	// var dataOri responses.UserOriResponseDTO
	var data responses.CustomerResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	log(ctx).Info("upstream request completed",
		slog.Int("status_code", data.StatusCode),
	)

	return data, nil
}

func GetApplication(ctx context.Context, c *beego.Controller, code string) (responses.CustomerResponseDTO, error) {
	host, _ := beego.AppConfig.String("systemBaseUrl")

	log(ctx).Info("forwarding request to upstream",
		slog.String("action", "GetApplication"),
	)

	request := api.NewRequest(
		host,
		"/v1/applications/"+code,
		api.GET)

	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	res, err := client.SendRequest(ctx)
	if err != nil {
		log(ctx).Error("upstream request failed")
		c.Data["json"] = err.Error()
		return responses.CustomerResponseDTO{}, err
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	// var dataOri responses.UserOriResponseDTO
	var data responses.CustomerResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	log(ctx).Info("upstream request completed",
		slog.Int("status_code", data.StatusCode),
	)

	return data, nil
}

func GetCurrency(ctx context.Context, c *beego.Controller, id string) (resp responses.CurrencyOriResponseDTO) {
	host, _ := beego.AppConfig.String("systemBaseUrl")

	log(ctx).Info("forwarding request to upstream",
		slog.String("action", "GetCurrency"),
	)

	request := api.NewRequest(
		host,
		"/v1/currencies/"+id,
		api.GET)

	// request.Params["Dob"] = req.Dob
	// request.Params["Gender"] = req.Gender
	// request.Params["PhoneNumber"] = req.PhoneNumber
	// request.Params["Username"] = req.Username
	// request.Params["MaritalStatus"] = ""
	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	res, err := client.SendRequest(ctx)
	if err != nil {
		log(ctx).Error("upstream request failed")
		c.Data["json"] = err.Error()
		return resp
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	var data responses.CurrencyOriResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	log(ctx).Info("upstream request completed")

	return data
}

func GetCurrencyByCode(ctx context.Context, c *beego.Controller, code string) (resp responses.CurrencyOriResponseDTO) {
	host, _ := beego.AppConfig.String("systemBaseUrl")

	log(ctx).Info("forwarding request to upstream",
		slog.String("action", "GetCurrencyByCode"),
	)

	request := api.NewRequest(
		host,
		"/v1/currencies/code/"+code,
		api.GET)

	// request.Params["Dob"] = req.Dob
	// request.Params["Gender"] = req.Gender
	// request.Params["PhoneNumber"] = req.PhoneNumber
	// request.Params["Username"] = req.Username
	// request.Params["MaritalStatus"] = ""
	// request.Params = {"UserId": strconv.Itoa(int(userid))}
	client := api.Client{
		Request: request,
		Type_:   "params",
	}
	res, err := client.SendRequest(ctx)
	if err != nil {
		log(ctx).Error("upstream request failed")
		c.Data["json"] = err.Error()
		return resp
	}
	defer res.Body.Close()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		c.Data["json"] = err.Error()
	}

	// data := map[string]interface{}{}
	var data responses.CurrencyOriResponseDTO
	json.Unmarshal(read, &data)
	c.Data["json"] = data

	log(ctx).Info("upstream request completed")

	return data
}
