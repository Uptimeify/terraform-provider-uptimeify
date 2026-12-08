data "uptimeify_customer" "shop" {
  name = "Example Shop GmbH"
}

# The keys are provider slugs from https://uptimeify.io/api/public/dependencies.
resource "uptimeify_third_party_monitor" "this" {
  customer_id = data.uptimeify_customer.shop.id
  name        = "Shop: external services"
  providers = {
    github = {}
    stripe = {
      alert_statuses = ["degraded", "partial_outage", "major_outage"]
    }
  }
}
