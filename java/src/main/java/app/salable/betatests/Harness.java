package app.salable.betatests;

import com.microsoft.kiota.ApiException;
import com.microsoft.kiota.MultipartBody;
import com.salable.sdk.Salable;
import com.salable.sdk.client.api.ApiRequestBuilder;
import com.salable.sdk.client.api.groups.item.grantees.GranteesRequestBuilder;
import com.salable.sdk.client.api.subscriptions.item.autorenew.PutStatusQueryParameterType;
import com.salable.sdk.client.api.usagerecords.GetStatusQueryParameterType;
import com.salable.sdk.client.models.ApiPaymentIntegrationsPost;
import com.salable.sdk.client.models.ApiSubscriptionsPost;
import com.salable.sdk.client.models.BatchCartActionsRequestSchema;
import com.salable.sdk.client.models.BatchCreateGranteesRequestSchema2;
import com.salable.sdk.client.models.BatchReceiptActionsRequestSchema;
import com.salable.sdk.client.models.BatchSubscriptionActionsRequestSchema;
import com.salable.sdk.client.models.ConsumeTokenRequestSchema;
import com.salable.sdk.client.models.CopyProductToLiveModeRequestSchema;
import com.salable.sdk.client.models.CreateCartItemRequestSchema;
import com.salable.sdk.client.models.CreateCartRequestSchema;
import com.salable.sdk.client.models.CreateEntitlementRequestSchema;
import com.salable.sdk.client.models.CreateGranteeRequestSchema;
import com.salable.sdk.client.models.CreateGroupRequestSchema;
import com.salable.sdk.client.models.CreateOwnerPortalRequestSchema;
import com.salable.sdk.client.models.CreateOwnerRequestSchema;
import com.salable.sdk.client.models.CreateProductRequestSchema;
import com.salable.sdk.client.models.CreateSubscriptionPortalRequestSchema;
import com.salable.sdk.client.models.CreateTierTagRequestSchema;
import com.salable.sdk.client.models.CreateWebhookRequestSchema;
import com.salable.sdk.client.models.GenerateCheckoutLinkRequestSchema;
import com.salable.sdk.client.models.PlanRequestSchema;
import com.salable.sdk.client.models.Post;
import com.salable.sdk.client.models.Put;
import com.salable.sdk.client.models.RecordUsageRequestSchema;
import com.salable.sdk.client.models.SavePlanRequestSchema;
import com.salable.sdk.client.models.UpdateCartRequestSchema;
import com.salable.sdk.client.models.UpdateEntitlementRequestSchema;
import com.salable.sdk.client.models.UpdateGranteeRequestSchema;
import com.salable.sdk.client.models.UpdateGroupRequestSchema;
import com.salable.sdk.client.models.UpdateLineItemRequestSchema;
import com.salable.sdk.client.models.UpdateLineItemRequestSchemaFlatRate;
import com.salable.sdk.client.models.UpdateOwnerRequestSchema;
import com.salable.sdk.client.models.UpdateProductRequestSchema;
import com.salable.sdk.client.models.UpdateSubscriptionItemsRequestSchema;
import com.salable.sdk.client.models.UpdateSubscriptionPlanLineItemSchema;
import com.salable.sdk.client.models.UpdateWebhookRequestSchema;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import okhttp3.OkHttpClient;
import okhttp3.Request;

/**
 * Exercises the published Java SDK against the live API. Any HTTP status counts as reached. Status
 * 0 is a client failure. 401 and 5xx are printed, not failed.
 */
public final class Harness {
  private static final String MISSING = "00000000-0000-0000-0000-000000000000";

  public static void main(String[] args) throws Exception {
    String key = apiKey();
    Map<String, Integer> pinned = run("pinned", client(key, null, false));
    Map<String, Integer> explicit = run("explicit-v1", client(key, "v1", false));
    Map<String, Integer> stripped = run("no-version-header", client(key, null, true));
    int mismatches = 0;
    for (String name : pinned.keySet()) {
      if (!kind(pinned.get(name)).equals(kind(explicit.get(name)))) {
        mismatches++;
        System.out.println(
            "KIND " + name + " pinned=" + pinned.get(name) + " explicit=" + explicit.get(name));
      }
    }
    if (mismatches > 0) {
      System.exit(1);
    }
    System.out.println("Pinned and explicit v1 agree. no-version statuses recorded=" + stripped.size());
  }

  private static Salable client(String key, String version, boolean strip) {
    OkHttpClient http =
        new OkHttpClient.Builder()
            .addNetworkInterceptor(
                chain -> {
                  Request request = chain.request();
                  if (strip) {
                    request = request.newBuilder().removeHeader("version").build();
                  }
                  return chain.proceed(request);
                })
            .build();
    Salable.Builder builder = Salable.builder(key).httpClient(http);
    if (version != null) {
      builder.version(version);
    }
    return builder.build();
  }

  private static Map<String, Integer> run(String mode, Salable salable) {
    ApiRequestBuilder api = salable.api;
    Map<String, Integer> statuses = new LinkedHashMap<>();
    Map<String, String> ids = new LinkedHashMap<>();
    String name = "beta-sdk-" + mode;

    step(statuses, ids, "products.list", () -> api.products().get());
    step(statuses, ids, "products.get", () -> api.products().byId(id(ids, "products.list")).get());
    step(statuses, ids, "plans.list", () -> api.plans().get());
    step(statuses, ids, "plans.get", () -> api.plans().byId(id(ids, "plans.list")).get());
    step(statuses, ids, "entitlements.list", () -> api.entitlements().get());
    step(statuses, ids, "entitlements.get", () -> api.entitlements().byId(id(ids, "entitlements.list")).get());
    step(
        statuses,
        ids,
        "entitlements.check",
        () -> api.entitlements().check().get(config -> config.queryParameters.granteeId = "beta-sdk-grantee"));
    step(statuses, ids, "subscriptions.list", () -> api.subscriptions().get());
    step(statuses, ids, "subscriptions.get", () -> api.subscriptions().byId(id(ids, "subscriptions.list")).get());
    step(
        statuses,
        ids,
        "subscriptions.invoices",
        () ->
            api.subscriptions()
                .byId(id(ids, "subscriptions.list"))
                .invoices()
                .get(config -> config.queryParameters.id = id(ids, "subscriptions.list")));
    step(statuses, ids, "owners.list", () -> api.owners().get());
    step(statuses, ids, "owners.get", () -> api.owners().byId(id(ids, "owners.list")).get());
    step(statuses, ids, "grantees.list", () -> api.grantees().get());
    step(statuses, ids, "grantees.get", () -> api.grantees().byId(id(ids, "grantees.list")).get());
    step(statuses, ids, "groups.list", () -> api.groups().get());
    step(statuses, ids, "groups.get", () -> api.groups().byId(id(ids, "groups.list")).get());
    step(statuses, ids, "lineItems.list", () -> api.lineItems().get());
    step(statuses, ids, "lineItems.get", () -> api.lineItems().byId(id(ids, "lineItems.list")).get());
    step(statuses, ids, "prices.list", () -> api.prices().get());
    step(statuses, ids, "prices.get", () -> api.prices().byId(id(ids, "prices.list")).get());
    step(statuses, ids, "currencyOptions.list", () -> api.currencyOptions().get());
    step(statuses, ids, "currencyOptions.get", () -> api.currencyOptions().byId(id(ids, "currencyOptions.list")).get());
    step(statuses, ids, "meters.list", () -> api.meters().get());
    step(statuses, ids, "tiers.list", () -> api.tiers().get());
    step(statuses, ids, "tiers.get", () -> api.tiers().byId(id(ids, "tiers.list")).get());
    step(statuses, ids, "tierTags.list", () -> api.tierTags().get());
    step(statuses, ids, "memberships.list", () -> api.memberships().get());
    step(statuses, ids, "memberships.get", () -> api.memberships().byId(id(ids, "memberships.list")).get());
    step(statuses, ids, "carts.list", () -> api.carts().get());
    step(statuses, ids, "carts.get", () -> api.carts().byId(id(ids, "carts.list")).get());
    step(statuses, ids, "receipts.list", () -> api.receipts().get());
    step(statuses, ids, "receipts.get", () -> api.receipts().byId(id(ids, "receipts.list")).get());
    step(statuses, ids, "receiptItems.list", () -> api.receiptItems().get());
    step(statuses, ids, "webhooks.list", () -> api.webhooks().get());
    step(statuses, ids, "webhooks.get", () -> api.webhooks().byId(id(ids, "webhooks.list")).get());
    step(statuses, ids, "events.list", () -> api.events().get());
    step(statuses, ids, "events.get", () -> api.events().byId(id(ids, "events.list")).get());
    step(statuses, ids, "eventAttempts.list", () -> api.eventAttempts().get());
    step(statuses, ids, "eventTypes.list", () -> api.eventTypes().get());
    step(statuses, ids, "destinations.list", () -> api.destinations().get());
    step(statuses, ids, "destinations.get", () -> api.destinations().byId(id(ids, "destinations.list")).get());
    step(statuses, ids, "apiKeys.list", () -> api.apiKeys().get());
    step(statuses, ids, "apiKeys.get", () -> api.apiKeys().byId(id(ids, "apiKeys.list")).get());
    step(statuses, ids, "paymentIntegrations.list", () -> api.paymentIntegrations().get());
    step(statuses, ids, "signingKeys.list", () -> api.signingKeys().get());
    step(statuses, ids, "tokens.list", () -> api.tokens().get());
    step(
        statuses,
        ids,
        "tokens.balance",
        () -> api.tokens().balance().get(config -> config.queryParameters.owner = "beta-sdk-owner"));
    step(statuses, ids, "ai.conversations.list", () -> api.ai().conversations().get());
    step(
        statuses,
        ids,
        "ai.conversations.get",
        () -> api.ai().conversations().byId(id(ids, "ai.conversations.list")).get());
    step(statuses, ids, "ai.messages.list", () -> api.ai().messages().get());
    step(statuses, ids, "subscriptionPlans.list", () -> api.subscriptionPlans().get());
    step(
        statuses,
        ids,
        "subscriptionPlans.get",
        () -> api.subscriptionPlans().byId(id(ids, "subscriptionPlans.list")).get());
    step(statuses, ids, "subscriptionPlanLineItems.list", () -> api.subscriptionPlanLineItems().get());
    step(
        statuses,
        ids,
        "subscriptionPlanLineItems.get",
        () -> api.subscriptionPlanLineItems().byId(MISSING).get());
    step(
        statuses,
        ids,
        "usageRecords.list",
        () ->
            api.usageRecords()
                .get(
                    config -> {
                      config.queryParameters.meterSlug = "beta-sdk-meter";
                      config.queryParameters.owner = "beta-sdk-owner";
                      config.queryParameters.status =
                          new GetStatusQueryParameterType[] {GetStatusQueryParameterType.Current};
                    }));
    step(statuses, ids, "products.export", () -> api.products().export().byId(id(ids, "products.list")).get());

    step(
        statuses,
        ids,
        "products.create",
        () -> {
          CreateProductRequestSchema product = new CreateProductRequestSchema();
          product.setName(name);
          product.setIsActive(true);
          return api.products().post(product);
        });
    step(
        statuses,
        ids,
        "products.update",
        () -> {
          UpdateProductRequestSchema updated = new UpdateProductRequestSchema();
          updated.setName(name + "-renamed");
          return api.products().byId(id(ids, "products.create", "products.list")).put(updated);
        });
    step(
        statuses,
        ids,
        "entitlements.create",
        () -> {
          CreateEntitlementRequestSchema entitlement = new CreateEntitlementRequestSchema();
          entitlement.setName(name);
          return api.entitlements().post(entitlement);
        });
    step(
        statuses,
        ids,
        "entitlements.update",
        () -> {
          UpdateEntitlementRequestSchema updated = new UpdateEntitlementRequestSchema();
          updated.setName(name + "-renamed");
          api.entitlements().byId(id(ids, "entitlements.create")).put(updated);
          return null;
        });
    step(
        statuses,
        ids,
        "grantees.create",
        () -> {
          CreateGranteeRequestSchema grantee = new CreateGranteeRequestSchema();
          grantee.setGranteeId(name + "-grantee");
          grantee.setName(name);
          return api.grantees().post(grantee);
        });
    step(
        statuses,
        ids,
        "grantees.update",
        () -> {
          UpdateGranteeRequestSchema updated = new UpdateGranteeRequestSchema();
          updated.setName(name + "-renamed");
          api.grantees().byId(id(ids, "grantees.create")).put(updated);
          return null;
        });
    step(
        statuses,
        ids,
        "grantees.batch",
        () -> api.grantees().batch().post(List.<BatchCreateGranteesRequestSchema2>of()));
    step(
        statuses,
        ids,
        "tierTags.create",
        () -> {
          CreateTierTagRequestSchema tag = new CreateTierTagRequestSchema();
          tag.setName(name);
          return api.tierTags().post(tag);
        });
    step(
        statuses,
        ids,
        "groups.create",
        () -> {
          CreateGroupRequestSchema group = new CreateGroupRequestSchema();
          group.setName(name);
          group.setOwner("beta-sdk-owner");
          return api.groups().post(group);
        });
    step(
        statuses,
        ids,
        "groups.update",
        () -> {
          UpdateGroupRequestSchema updated = new UpdateGroupRequestSchema();
          updated.setName(name + "-renamed");
          api.groups().byId(id(ids, "groups.create")).put(updated);
          return null;
        });
    step(
        statuses,
        ids,
        "groups.grantees",
        () -> {
          api.groups()
              .byId(id(ids, "groups.create"))
              .grantees()
              .post(List.<GranteesRequestBuilder.ManageGranteesRequestSchema>of());
          return null;
        });
    step(
        statuses,
        ids,
        "webhooks.create",
        () -> {
          CreateWebhookRequestSchema hook = new CreateWebhookRequestSchema();
          hook.setName(name);
          hook.setUrl("https://example.com/salable-beta-sdk");
          return api.webhooks().post(hook);
        });
    step(
        statuses,
        ids,
        "webhooks.update",
        () -> {
          UpdateWebhookRequestSchema updated = new UpdateWebhookRequestSchema();
          updated.setName(name + "-renamed");
          api.webhooks().byId(id(ids, "webhooks.create")).patch(updated);
          return null;
        });
    step(
        statuses,
        ids,
        "webhooks.ping",
        () -> {
          api.webhooks().byId(id(ids, "webhooks.create")).ping().post();
          return null;
        });
    step(
        statuses,
        ids,
        "owners.create",
        () -> {
          CreateOwnerRequestSchema owner = new CreateOwnerRequestSchema();
          owner.setName(name);
          owner.setValue(name + "-owner");
          return api.owners().post(owner);
        });
    step(
        statuses,
        ids,
        "owners.update",
        () -> {
          UpdateOwnerRequestSchema updated = new UpdateOwnerRequestSchema();
          updated.setEmail("beta-sdk@example.com");
          api.owners().byId(MISSING).put(updated);
          return null;
        });
    step(
        statuses,
        ids,
        "owners.portal",
        () -> api.owners().byId(MISSING).portal().post(new CreateOwnerPortalRequestSchema()));
    step(statuses, ids, "apiKeys.create", () -> api.apiKeys().post());
    step(
        statuses,
        ids,
        "plans.create",
        () -> {
          PlanRequestSchema plan = new PlanRequestSchema();
          plan.setName(name);
          plan.setProductId(id(ids, "products.create", "products.list"));
          return api.plans().post(plan);
        });
    step(statuses, ids, "plans.save", () -> api.plans().save().post(new SavePlanRequestSchema()));
    step(
        statuses,
        ids,
        "plans.update",
        () -> {
          PlanRequestSchema plan = new PlanRequestSchema();
          plan.setName(name + "-plan");
          return api.plans().byId(MISSING).put(plan);
        });
    step(
        statuses,
        ids,
        "lineItems.update",
        () -> {
          UpdateLineItemRequestSchemaFlatRate flat = new UpdateLineItemRequestSchemaFlatRate();
          flat.setName(name);
          UpdateLineItemRequestSchema body = new UpdateLineItemRequestSchema();
          body.setUpdateLineItemRequestSchemaFlatRate(flat);
          return api.lineItems().byId(MISSING).put(body);
        });
    step(
        statuses,
        ids,
        "lineItems.archive",
        () -> {
          api.lineItems().byId(MISSING).archive().post();
          return null;
        });
    step(
        statuses,
        ids,
        "lineItems.delete",
        () -> {
          api.lineItems().byId(MISSING).delete();
          return null;
        });
    step(statuses, ids, "checkout.create", () -> api.checkout().post(new Post()));
    step(statuses, ids, "subscriptions.create", () -> api.subscriptions().post(new ApiSubscriptionsPost()));
    step(
        statuses,
        ids,
        "subscriptions.cancel",
        () -> {
          api.subscriptions().byId(MISSING).cancel().post();
          return null;
        });
    step(
        statuses,
        ids,
        "subscriptions.delete",
        () -> {
          api.subscriptions().byId(MISSING).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "subscriptions.autoRenew",
        () -> {
          api.subscriptions()
              .byId(MISSING)
              .autoRenew()
              .put(config -> config.queryParameters.status = PutStatusQueryParameterType.Enable);
          return null;
        });
    step(
        statuses,
        ids,
        "subscriptions.items",
        () -> {
          api.subscriptions().byId(MISSING).items().put(new UpdateSubscriptionItemsRequestSchema());
          return null;
        });
    step(
        statuses,
        ids,
        "subscriptions.portal",
        () -> api.subscriptions().byId(MISSING).portal().post(new CreateSubscriptionPortalRequestSchema()));
    step(
        statuses,
        ids,
        "subscriptions.batch",
        () -> api.subscriptions().batch().post(new BatchSubscriptionActionsRequestSchema()));
    step(statuses, ids, "carts.create", () -> api.carts().post(new CreateCartRequestSchema()));
    step(
        statuses,
        ids,
        "carts.update",
        () -> {
          api.carts().byId(MISSING).put(new UpdateCartRequestSchema());
          return null;
        });
    step(
        statuses,
        ids,
        "carts.delete",
        () -> {
          api.carts().byId(MISSING).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "carts.checkout",
        () -> api.carts().byId(MISSING).checkout().post(new GenerateCheckoutLinkRequestSchema()));
    step(statuses, ids, "carts.batch", () -> api.carts().batch().post(new BatchCartActionsRequestSchema()));
    step(statuses, ids, "cartItems.create", () -> api.cartItems().post(new CreateCartItemRequestSchema()));
    step(
        statuses,
        ids,
        "cartItems.delete",
        () -> {
          api.cartItems().byId(MISSING).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "usage.record",
        () -> {
          api.usage().record().post(new RecordUsageRequestSchema());
          return null;
        });
    step(
        statuses,
        ids,
        "tokens.consume",
        () -> {
          api.tokens().consume().post(new ConsumeTokenRequestSchema());
          return null;
        });
    step(
        statuses,
        ids,
        "prices.archive",
        () -> {
          api.prices().byId(MISSING).archive().post();
          return null;
        });
    step(
        statuses,
        ids,
        "prices.delete",
        () -> {
          api.prices().byId(MISSING).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "plans.archive",
        () -> {
          api.plans().byId(MISSING).archive().post();
          return null;
        });
    step(
        statuses,
        ids,
        "plans.delete",
        () -> {
          api.plans().byId(MISSING).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "products.archive",
        () -> {
          api.products().byId(MISSING).archive().post();
          return null;
        });
    step(
        statuses,
        ids,
        "products.copyToLiveMode",
        () -> {
          CopyProductToLiveModeRequestSchema body = new CopyProductToLiveModeRequestSchema();
          body.setId(MISSING);
          return api.products().copyToLiveMode().post(body);
        });
    step(
        statuses,
        ids,
        "products.import",
        () -> {
          MultipartBody body = new MultipartBody();
          body.addOrReplacePart("file", "application/yaml", "name: beta-sdk\n");
          api.products().importEscaped().post(body);
          return null;
        });
    step(
        statuses,
        ids,
        "paymentIntegrations.create",
        () -> {
          api.paymentIntegrations().post(new ApiPaymentIntegrationsPost());
          return null;
        });
    step(statuses, ids, "paymentIntegrations.onboarding", () -> api.paymentIntegrations().byId(MISSING).onboarding().post());
    step(statuses, ids, "stripe.accountSession", () -> api.stripe().accountSession().post());
    step(
        statuses,
        ids,
        "destinations.retry",
        () -> {
          api.destinations().byId(MISSING).post();
          return null;
        });
    step(
        statuses,
        ids,
        "receipts.delete",
        () -> {
          api.receipts().byId(MISSING).delete();
          return null;
        });
    step(statuses, ids, "receipts.batch", () -> api.receipts().batch().post(new BatchReceiptActionsRequestSchema()));
    step(
        statuses,
        ids,
        "subscriptionPlanLineItems.update",
        () -> {
          api.subscriptionPlanLineItems().byId(MISSING).put(new UpdateSubscriptionPlanLineItemSchema());
          return null;
        });
    step(
        statuses,
        ids,
        "subscriptionPlanLineItems.sync",
        () -> {
          api.subscriptionPlanLineItems().byId(MISSING).sync().put();
          return null;
        });
    step(
        statuses,
        ids,
        "subscriptionPlans.seats",
        () -> {
          api.subscriptionPlans().byId(MISSING).seats().put(new Put());
          return null;
        });
    step(
        statuses,
        ids,
        "webhooks.delete",
        () -> {
          api.webhooks().byId(id(ids, "webhooks.create")).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "groups.delete",
        () -> {
          api.groups().byId(id(ids, "groups.create")).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "grantees.delete",
        () -> {
          api.grantees().byId(id(ids, "grantees.create")).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "entitlements.delete",
        () -> {
          api.entitlements().byId(id(ids, "entitlements.create")).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "owners.delete",
        () -> {
          api.owners().byId(id(ids, "owners.create")).delete();
          return null;
        });
    step(
        statuses,
        ids,
        "products.delete",
        () -> {
          api.products().byId(id(ids, "products.create", "products.list")).delete();
          return null;
        });

    int ok = 0;
    int reached = 0;
    int fail = 0;
    for (int status : statuses.values()) {
      if (status == 0) {
        fail++;
      } else if (status >= 200 && status < 300) {
        ok++;
      } else {
        reached++;
      }
    }
    System.out.println(mode + " methods=" + statuses.size() + " ok=" + ok + " reached=" + reached + " fail=" + fail);
    statuses.forEach(
        (step, status) -> {
          if (status == 0 || status == 401 || status >= 500) {
            System.out.println("NOTE " + mode + " " + step + " status=" + status);
          }
        });
    return statuses;
  }

  private static void step(Map<String, Integer> statuses, Map<String, String> ids, String name, Call call) {
    try {
      Object value = call.get();
      String found = idOf(value);
      if (!found.isBlank()) {
        ids.put(name, found);
      }
      statuses.put(name, 200);
    } catch (ApiException exception) {
      statuses.put(name, exception.getResponseStatusCode());
    } catch (Exception exception) {
      statuses.put(name, 0);
      System.out.println("FAIL " + name + " " + exception.getClass().getSimpleName() + " " + exception.getMessage());
    }
  }

  private static String id(Map<String, String> ids, String... keys) {
    for (String key : keys) {
      String found = ids.get(key);
      if (found != null && !found.isBlank()) {
        return found;
      }
    }
    return MISSING;
  }

  private static String idOf(Object value) {
    if (value == null) {
      return "";
    }
    String direct = readId(value);
    if (!direct.isBlank()) {
      return direct;
    }
    try {
      Object data = value.getClass().getMethod("getData").invoke(value);
      if (data instanceof List<?> list && !list.isEmpty()) {
        return readId(list.get(0));
      }
      if (data != null && !(data instanceof List<?>)) {
        return readId(data);
      }
    } catch (ReflectiveOperationException ignored) {
      return "";
    }
    return "";
  }

  private static String readId(Object value) {
    try {
      Object id = value.getClass().getMethod("getId").invoke(value);
      return id == null ? "" : id.toString();
    } catch (ReflectiveOperationException ignored) {
      return "";
    }
  }

  private static String kind(int status) {
    return status == 0 ? "fail" : "reached";
  }

  private static String apiKey() throws Exception {
    String fromEnv = System.getenv("SALABLE_API_KEY");
    if (fromEnv != null && !fromEnv.isBlank()) {
      return fromEnv.trim();
    }
    Path file = Path.of(".env");
    if (!Files.exists(file)) {
      throw new IllegalStateException("Set SALABLE_API_KEY or create java/.env");
    }
    for (String line : Files.readAllLines(file)) {
      if (line.startsWith("SALABLE_API_KEY=")) {
        return line.substring("SALABLE_API_KEY=".length()).trim();
      }
    }
    throw new IllegalStateException("SALABLE_API_KEY is missing");
  }

  @FunctionalInterface
  private interface Call {
    Object get() throws Exception;
  }
}
