package main

import (
	"context"
	"regexp"

	abstractions "github.com/microsoft/kiota-abstractions-go"
	"github.com/microsoft/kiota-abstractions-go/serialization"
	jsonserialization "github.com/microsoft/kiota-serialization-json-go"
	"github.com/salable/go-sdk"
	"github.com/salable/go-sdk/sdk/api"
	autorenew "github.com/salable/go-sdk/sdk/api/subscriptions/item/autorenew"
	usagerecords "github.com/salable/go-sdk/sdk/api/usagerecords"
	"github.com/salable/go-sdk/sdk/models"
)

const (
	operationCount = 113
	missingID      = "00000000-0000-0000-0000-000000000000"
)

var idPattern = regexp.MustCompile(`"id"\s*:\s*"([^"]+)"`)

type suite struct {
	ctx    context.Context
	mode   string
	client *salable.Salable
	report *report
	ids    map[string]string
}

func runSuite(ctx context.Context, mode string, client *salable.Salable) *report {
	s := &suite{
		ctx:    ctx,
		mode:   mode,
		client: client,
		report: &report{mode: mode},
		ids:    map[string]string{},
	}
	s.reads()
	s.writes()
	return s.report
}

func (s *suite) step(name string, fn func() (any, error)) {
	value, err := fn()
	s.report.add(name, value, err)
	if err == nil {
		if id := firstID(value); id != "" {
			s.ids[name] = id
		}
	}
}

func (s *suite) id(keys ...string) string {
	for _, key := range keys {
		if value := s.ids[key]; value != "" {
			return value
		}
	}
	return missingID
}

func firstID(value any) string {
	parsable, ok := value.(serialization.Parsable)
	if !ok || parsable == nil {
		return ""
	}
	writer, err := jsonserialization.NewJsonSerializationWriterFactory().GetSerializationWriter("application/json")
	if err != nil {
		return ""
	}
	if err := parsable.Serialize(writer); err != nil {
		return ""
	}
	content, err := writer.GetSerializedContent()
	if err != nil {
		return ""
	}
	match := idPattern.FindStringSubmatch(string(content))
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

func str(value string) *string { return &value }

func (s *suite) reads() {
	apiRoot := s.client.Api
	s.step("products.list", func() (any, error) { return apiRoot.Products().Get(s.ctx, nil) })
	s.step("products.get", func() (any, error) { return apiRoot.Products().ById(s.id("products.list")).Get(s.ctx, nil) })
	s.step("plans.list", func() (any, error) { return apiRoot.Plans().Get(s.ctx, nil) })
	s.step("plans.get", func() (any, error) { return apiRoot.Plans().ById(s.id("plans.list")).Get(s.ctx, nil) })
	s.step("entitlements.list", func() (any, error) { return apiRoot.Entitlements().Get(s.ctx, nil) })
	s.step("entitlements.get", func() (any, error) { return apiRoot.Entitlements().ById(s.id("entitlements.list")).Get(s.ctx, nil) })
	grantee := "beta-sdk-grantee"
	s.step("entitlements.check", func() (any, error) {
		return apiRoot.Entitlements().Check().Get(s.ctx, &abstractions.RequestConfiguration[api.EntitlementsCheckRequestBuilderGetQueryParameters]{
			QueryParameters: &api.EntitlementsCheckRequestBuilderGetQueryParameters{GranteeId: &grantee},
		})
	})
	s.step("subscriptions.list", func() (any, error) { return apiRoot.Subscriptions().Get(s.ctx, nil) })
	s.step("subscriptions.get", func() (any, error) {
		return apiRoot.Subscriptions().ById(s.id("subscriptions.list")).Get(s.ctx, nil)
	})
	s.step("subscriptions.invoices", func() (any, error) {
		return apiRoot.Subscriptions().ById(s.id("subscriptions.list")).Invoices().Get(s.ctx, &abstractions.RequestConfiguration[api.SubscriptionsItemInvoicesRequestBuilderGetQueryParameters]{
			QueryParameters: &api.SubscriptionsItemInvoicesRequestBuilderGetQueryParameters{Id: str(s.id("subscriptions.list"))},
		})
	})
	s.step("owners.list", func() (any, error) { return apiRoot.Owners().Get(s.ctx, nil) })
	s.step("owners.get", func() (any, error) { return apiRoot.Owners().ById(s.id("owners.list")).Get(s.ctx, nil) })
	s.step("grantees.list", func() (any, error) { return apiRoot.Grantees().Get(s.ctx, nil) })
	s.step("grantees.get", func() (any, error) { return apiRoot.Grantees().ById(s.id("grantees.list")).Get(s.ctx, nil) })
	s.step("groups.list", func() (any, error) { return apiRoot.Groups().Get(s.ctx, nil) })
	s.step("groups.get", func() (any, error) { return apiRoot.Groups().ById(s.id("groups.list")).Get(s.ctx, nil) })
	s.step("lineItems.list", func() (any, error) { return apiRoot.LineItems().Get(s.ctx, nil) })
	s.step("lineItems.get", func() (any, error) { return apiRoot.LineItems().ById(s.id("lineItems.list")).Get(s.ctx, nil) })
	s.step("prices.list", func() (any, error) { return apiRoot.Prices().Get(s.ctx, nil) })
	s.step("prices.get", func() (any, error) { return apiRoot.Prices().ById(s.id("prices.list")).Get(s.ctx, nil) })
	s.step("currencyOptions.list", func() (any, error) { return apiRoot.CurrencyOptions().Get(s.ctx, nil) })
	s.step("currencyOptions.get", func() (any, error) {
		return apiRoot.CurrencyOptions().ById(s.id("currencyOptions.list")).Get(s.ctx, nil)
	})
	s.step("meters.list", func() (any, error) { return apiRoot.Meters().Get(s.ctx, nil) })
	s.step("tiers.list", func() (any, error) { return apiRoot.Tiers().Get(s.ctx, nil) })
	s.step("tiers.get", func() (any, error) { return apiRoot.Tiers().ById(s.id("tiers.list")).Get(s.ctx, nil) })
	s.step("tierTags.list", func() (any, error) { return apiRoot.TierTags().Get(s.ctx, nil) })
	s.step("memberships.list", func() (any, error) { return apiRoot.Memberships().Get(s.ctx, nil) })
	s.step("memberships.get", func() (any, error) { return apiRoot.Memberships().ById(s.id("memberships.list")).Get(s.ctx, nil) })
	s.step("carts.list", func() (any, error) { return apiRoot.Carts().Get(s.ctx, nil) })
	s.step("carts.get", func() (any, error) { return apiRoot.Carts().ById(s.id("carts.list")).Get(s.ctx, nil) })
	s.step("receipts.list", func() (any, error) { return apiRoot.Receipts().Get(s.ctx, nil) })
	s.step("receipts.get", func() (any, error) { return apiRoot.Receipts().ById(s.id("receipts.list")).Get(s.ctx, nil) })
	s.step("webhooks.list", func() (any, error) { return apiRoot.Webhooks().Get(s.ctx, nil) })
	s.step("webhooks.get", func() (any, error) { return apiRoot.Webhooks().ById(s.id("webhooks.list")).Get(s.ctx, nil) })
	s.step("events.list", func() (any, error) { return apiRoot.Events().Get(s.ctx, nil) })
	s.step("events.get", func() (any, error) { return apiRoot.Events().ById(s.id("events.list")).Get(s.ctx, nil) })
	s.step("destinations.list", func() (any, error) { return apiRoot.Destinations().Get(s.ctx, nil) })
	s.step("destinations.get", func() (any, error) { return apiRoot.Destinations().ById(s.id("destinations.list")).Get(s.ctx, nil) })
	s.step("eventAttempts.list", func() (any, error) { return apiRoot.EventAttempts().Get(s.ctx, nil) })
	s.step("apiKeys.list", func() (any, error) { return apiRoot.ApiKeys().Get(s.ctx, nil) })
	s.step("apiKeys.get", func() (any, error) { return apiRoot.ApiKeys().ById(s.id("apiKeys.list")).Get(s.ctx, nil) })
	s.step("paymentIntegrations.list", func() (any, error) { return apiRoot.PaymentIntegrations().Get(s.ctx, nil) })
	s.step("signingKeys.list", func() (any, error) { return apiRoot.SigningKeys().Get(s.ctx, nil) })
	s.step("tokens.list", func() (any, error) { return apiRoot.Tokens().Get(s.ctx, nil) })
	owner := "beta-sdk-owner"
	s.step("tokens.balance", func() (any, error) {
		return apiRoot.Tokens().Balance().Get(s.ctx, &abstractions.RequestConfiguration[api.TokensBalanceRequestBuilderGetQueryParameters]{
			QueryParameters: &api.TokensBalanceRequestBuilderGetQueryParameters{Owner: &owner},
		})
	})
	s.step("ai.conversations.list", func() (any, error) { return apiRoot.Ai().Conversations().Get(s.ctx, nil) })
	s.step("ai.conversations.get", func() (any, error) {
		return apiRoot.Ai().Conversations().ById(s.id("ai.conversations.list")).Get(s.ctx, nil)
	})
	s.step("ai.messages.list", func() (any, error) { return apiRoot.Ai().Messages().Get(s.ctx, nil) })
	s.step("subscriptionPlans.list", func() (any, error) { return apiRoot.SubscriptionPlans().Get(s.ctx, nil) })
	s.step("subscriptionPlans.get", func() (any, error) {
		return apiRoot.SubscriptionPlans().ById(s.id("subscriptionPlans.list")).Get(s.ctx, nil)
	})
	s.step("subscriptionPlanLineItems.get", func() (any, error) {
		return apiRoot.SubscriptionPlanLineItems().ById(missingID).Get(s.ctx, nil)
	})
	meter := "beta-sdk-meter"
	status := usagerecords.CURRENT_GETSTATUSQUERYPARAMETERTYPE
	s.step("usageRecords.list", func() (any, error) {
		return apiRoot.UsageRecords().Get(s.ctx, &abstractions.RequestConfiguration[api.UsageRecordsRequestBuilderGetQueryParameters]{
			QueryParameters: &api.UsageRecordsRequestBuilderGetQueryParameters{
				MeterSlug: &meter,
				Owner:     &owner,
				Status:    []usagerecords.GetStatusQueryParameterType{status},
			},
		})
	})
	s.step("products.export", func() (any, error) {
		body, err := apiRoot.Products().Export().ById(s.id("products.list")).Get(s.ctx, nil)
		return body, err
	})
}

func (s *suite) writes() {
	apiRoot := s.client.Api
	name := "beta-sdk-" + s.mode
	active := true

	product := models.NewCreateProductRequestSchema()
	product.SetName(&name)
	product.SetIsActive(&active)
	s.step("products.create", func() (any, error) { return apiRoot.Products().Post(s.ctx, product, nil) })
	productID := s.id("products.create", "products.list")

	updated := models.NewUpdateProductRequestSchema()
	renamed := name + "-renamed"
	updated.SetName(&renamed)
	s.step("products.update", func() (any, error) {
		return apiRoot.Products().ById(productID).Put(s.ctx, updated, nil)
	})

	entitlement := models.NewCreateEntitlementRequestSchema()
	entitlement.SetName(&name)
	s.step("entitlements.create", func() (any, error) { return apiRoot.Entitlements().Post(s.ctx, entitlement, nil) })
	entitlementID := s.id("entitlements.create")
	entitlementUpdate := models.NewUpdateEntitlementRequestSchema()
	entitlementName := name + "-renamed"
	entitlementUpdate.SetName(&entitlementName)
	s.step("entitlements.update", func() (any, error) {
		return nil, apiRoot.Entitlements().ById(entitlementID).Put(s.ctx, entitlementUpdate, nil)
	})

	grantee := models.NewCreateGranteeRequestSchema()
	granteeID := name + "-grantee"
	grantee.SetGranteeId(&granteeID)
	grantee.SetName(&name)
	s.step("grantees.create", func() (any, error) { return apiRoot.Grantees().Post(s.ctx, grantee, nil) })
	createdGrantee := s.id("grantees.create")
	granteeUpdate := models.NewUpdateGranteeRequestSchema()
	granteeUpdate.SetName(str(name + "-renamed"))
	s.step("grantees.update", func() (any, error) {
		return nil, apiRoot.Grantees().ById(createdGrantee).Put(s.ctx, granteeUpdate, nil)
	})

	tag := models.NewCreateTierTagRequestSchema()
	tag.SetName(&name)
	s.step("tierTags.create", func() (any, error) { return apiRoot.TierTags().Post(s.ctx, tag, nil) })

	group := models.NewCreateGroupRequestSchema()
	group.SetName(&name)
	group.SetOwner(str("beta-sdk-owner"))
	s.step("groups.create", func() (any, error) { return apiRoot.Groups().Post(s.ctx, group, nil) })
	groupID := s.id("groups.create")
	groupUpdate := models.NewUpdateGroupRequestSchema()
	groupUpdate.SetName(str(name + "-renamed"))
	s.step("groups.update", func() (any, error) {
		return nil, apiRoot.Groups().ById(groupID).Put(s.ctx, groupUpdate, nil)
	})
	s.step("groups.grantees", func() (any, error) {
		var body []api.ManageGranteesRequestSchemaable
		return nil, apiRoot.Groups().ById(groupID).Grantees().Post(s.ctx, body, nil)
	})

	hook := models.NewCreateWebhookRequestSchema()
	hook.SetName(&name)
	hook.SetUrl(str("https://example.com/salable-beta-sdk"))
	s.step("webhooks.create", func() (any, error) { return apiRoot.Webhooks().Post(s.ctx, hook, nil) })
	hookID := s.id("webhooks.create")
	hookUpdate := models.NewUpdateWebhookRequestSchema()
	hookUpdate.SetName(str(name + "-renamed"))
	s.step("webhooks.update", func() (any, error) {
		return nil, apiRoot.Webhooks().ById(hookID).Patch(s.ctx, hookUpdate, nil)
	})
	s.step("webhooks.ping", func() (any, error) {
		return nil, apiRoot.Webhooks().ById(hookID).Ping().Post(s.ctx, nil)
	})

	ownerID := missingID
	ownerUpdate := models.NewUpdateOwnerRequestSchema()
	ownerUpdate.SetEmail(str("beta-sdk@example.com"))
	s.step("owners.update", func() (any, error) {
		return nil, apiRoot.Owners().ById(ownerID).Put(s.ctx, ownerUpdate, nil)
	})
	portal := models.NewCreateOwnerPortalRequestSchema()
	s.step("owners.portal", func() (any, error) {
		return apiRoot.Owners().ById(ownerID).Portal().Post(s.ctx, portal, nil)
	})

	s.step("apiKeys.create", func() (any, error) {
		return apiRoot.ApiKeys().Post(s.ctx, nil)
	})

	plan := models.NewPlanRequestSchema()
	plan.SetName(&name)
	plan.SetProductId(&productID)
	s.step("plans.create", func() (any, error) { return apiRoot.Plans().Post(s.ctx, plan, nil) })
	s.step("plans.save", func() (any, error) { return apiRoot.Plans().Save().Post(s.ctx, models.NewSavePlanRequestSchema(), nil) })
	planUpdate := models.NewPlanRequestSchema()
	planUpdate.SetName(str(name + "-plan"))
	s.step("plans.update", func() (any, error) {
		return apiRoot.Plans().ById(missingID).Put(s.ctx, planUpdate, nil)
	})

	s.step("lineItems.update", func() (any, error) {
		return apiRoot.LineItems().ById(missingID).Put(s.ctx, models.NewUpdateLineItemRequestSchema(), nil)
	})
	s.step("lineItems.archive", func() (any, error) {
		return nil, apiRoot.LineItems().ById(missingID).Archive().Post(s.ctx, nil)
	})

	s.step("checkout.create", func() (any, error) {
		return apiRoot.Checkout().Post(s.ctx, models.NewPost(), nil)
	})
	s.step("subscriptions.create", func() (any, error) {
		return apiRoot.Subscriptions().Post(s.ctx, models.NewApiSubscriptionsPost(), nil)
	})
	s.step("subscriptions.cancel", func() (any, error) {
		return nil, apiRoot.Subscriptions().ById(missingID).Cancel().Post(s.ctx, nil)
	})
	s.step("subscriptions.delete", func() (any, error) {
		return nil, apiRoot.Subscriptions().ById(missingID).Delete(s.ctx, nil)
	})
	enable := autorenew.ENABLE_PUTSTATUSQUERYPARAMETERTYPE
	s.step("subscriptions.autoRenew", func() (any, error) {
		return nil, apiRoot.Subscriptions().ById(missingID).AutoRenew().Put(s.ctx, &abstractions.RequestConfiguration[api.SubscriptionsItemAutoRenewRequestBuilderPutQueryParameters]{
			QueryParameters: &api.SubscriptionsItemAutoRenewRequestBuilderPutQueryParameters{Status: &enable},
		})
	})
	s.step("subscriptions.items", func() (any, error) {
		return nil, apiRoot.Subscriptions().ById(missingID).Items().Put(s.ctx, models.NewUpdateSubscriptionItemsRequestSchema(), nil)
	})
	subPortal := models.NewCreateSubscriptionPortalRequestSchema()
	s.step("subscriptions.portal", func() (any, error) {
		return apiRoot.Subscriptions().ById(missingID).Portal().Post(s.ctx, subPortal, nil)
	})
	s.step("subscriptions.batch", func() (any, error) {
		return apiRoot.Subscriptions().Batch().Post(s.ctx, models.NewBatchSubscriptionActionsRequestSchema(), nil)
	})

	s.step("carts.create", func() (any, error) { return apiRoot.Carts().Post(s.ctx, models.NewCreateCartRequestSchema(), nil) })
	s.step("carts.update", func() (any, error) {
		return nil, apiRoot.Carts().ById(missingID).Put(s.ctx, models.NewUpdateCartRequestSchema(), nil)
	})
	s.step("carts.delete", func() (any, error) { return nil, apiRoot.Carts().ById(missingID).Delete(s.ctx, nil) })
	s.step("carts.checkout", func() (any, error) {
		return apiRoot.Carts().ById(missingID).Checkout().Post(s.ctx, models.NewGenerateCheckoutLinkRequestSchema(), nil)
	})
	s.step("carts.batch", func() (any, error) {
		return apiRoot.Carts().Batch().Post(s.ctx, models.NewBatchCartActionsRequestSchema(), nil)
	})
	s.step("cartItems.create", func() (any, error) {
		return apiRoot.CartItems().Post(s.ctx, models.NewCreateCartItemRequestSchema(), nil)
	})
	s.step("cartItems.delete", func() (any, error) { return nil, apiRoot.CartItems().ById(missingID).Delete(s.ctx, nil) })

	s.step("usage.record", func() (any, error) {
		return nil, apiRoot.Usage().Record().Post(s.ctx, models.NewRecordUsageRequestSchema(), nil)
	})
	s.step("tokens.consume", func() (any, error) {
		return nil, apiRoot.Tokens().Consume().Post(s.ctx, models.NewConsumeTokenRequestSchema(), nil)
	})
	s.step("prices.archive", func() (any, error) { return nil, apiRoot.Prices().ById(missingID).Archive().Post(s.ctx, nil) })
	s.step("prices.delete", func() (any, error) { return nil, apiRoot.Prices().ById(missingID).Delete(s.ctx, nil) })
	s.step("plans.archive", func() (any, error) { return nil, apiRoot.Plans().ById(missingID).Archive().Post(s.ctx, nil) })
	s.step("plans.delete", func() (any, error) { return nil, apiRoot.Plans().ById(missingID).Delete(s.ctx, nil) })
	s.step("products.archive", func() (any, error) { return nil, apiRoot.Products().ById(missingID).Archive().Post(s.ctx, nil) })
	copyBody := models.NewCopyProductToLiveModeRequestSchema()
	copyBody.SetId(str(missingID))
	s.step("products.copyToLiveMode", func() (any, error) {
		return apiRoot.Products().CopyToLiveMode().Post(s.ctx, copyBody, nil)
	})
	s.step("products.import", func() (any, error) {
		body := abstractions.NewMultipartBody()
		_ = body.AddOrReplacePart("file", "application/yaml", "name: beta-sdk\n")
		return nil, apiRoot.Products().Import().Post(s.ctx, body, nil)
	})

	s.step("paymentIntegrations.create", func() (any, error) {
		return nil, apiRoot.PaymentIntegrations().Post(s.ctx, models.NewApiPaymentIntegrationsPost(), nil)
	})
	s.step("paymentIntegrations.onboarding", func() (any, error) {
		return apiRoot.PaymentIntegrations().ById(missingID).Onboarding().Post(s.ctx, nil)
	})
	s.step("stripe.accountSession", func() (any, error) {
		return apiRoot.Stripe().AccountSession().Post(s.ctx, nil)
	})
	s.step("destinations.retry", func() (any, error) {
		return nil, apiRoot.Destinations().ById(missingID).Post(s.ctx, nil)
	})
	s.step("receipts.delete", func() (any, error) { return nil, apiRoot.Receipts().ById(missingID).Delete(s.ctx, nil) })
	s.step("receipts.batch", func() (any, error) {
		return apiRoot.Receipts().Batch().Post(s.ctx, models.NewBatchReceiptActionsRequestSchema(), nil)
	})
	s.step("subscriptionPlanLineItems.update", func() (any, error) {
		return nil, apiRoot.SubscriptionPlanLineItems().ById(missingID).Put(s.ctx, models.NewUpdateSubscriptionPlanLineItemSchema(), nil)
	})
	s.step("subscriptionPlanLineItems.sync", func() (any, error) {
		return nil, apiRoot.SubscriptionPlanLineItems().ById(missingID).Sync().Put(s.ctx, nil)
	})
	s.step("subscriptionPlans.seats", func() (any, error) {
		return nil, apiRoot.SubscriptionPlans().ById(missingID).Seats().Put(s.ctx, models.NewPut(), nil)
	})

	s.step("webhooks.delete", func() (any, error) { return nil, apiRoot.Webhooks().ById(hookID).Delete(s.ctx, nil) })
	s.step("groups.delete", func() (any, error) { return nil, apiRoot.Groups().ById(groupID).Delete(s.ctx, nil) })
	s.step("grantees.delete", func() (any, error) { return nil, apiRoot.Grantees().ById(createdGrantee).Delete(s.ctx, nil) })
	s.step("entitlements.delete", func() (any, error) {
		return nil, apiRoot.Entitlements().ById(entitlementID).Delete(s.ctx, nil)
	})
	s.step("owners.delete", func() (any, error) { return nil, apiRoot.Owners().ById(ownerID).Delete(s.ctx, nil) })
	s.step("products.delete", func() (any, error) { return nil, apiRoot.Products().ById(productID).Delete(s.ctx, nil) })
}
