# A monitor of the page's customer
resource "uptimeify_status_page_component" "shop" {
  status_page_id = tonumber(uptimeify_status_page.acme.id)
  source_kind    = "monitor"
  monitor_type   = "http"
  monitor_id     = tonumber(uptimeify_website.shop.id)
  group_id       = uptimeify_status_page_component_group.core.group_id
}

# A status you set yourself
resource "uptimeify_status_page_component" "support" {
  status_page_id = tonumber(uptimeify_status_page.acme.id)
  source_kind    = "manual"
  name           = "Phone support"
  manual_status  = "operational"
}

# A third-party provider; follows its published status. It must be in a third-party monitor of the
# page's customer.
resource "uptimeify_third_party_monitor" "acme" {
  customer_id = uptimeify_status_page.acme.customer_id
  name        = "Acme: external services"
  providers   = { github = {} }
}

resource "uptimeify_status_page_component" "github" {
  status_page_id  = tonumber(uptimeify_status_page.acme.id)
  source_kind     = "dependency"
  dependency_slug = "github"

  depends_on = [uptimeify_third_party_monitor.acme]
}
