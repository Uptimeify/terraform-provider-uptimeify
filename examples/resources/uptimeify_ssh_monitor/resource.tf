resource "uptimeify_ssh_monitor" "this" {
  customer_id = 12
  name        = "Bastion"
  hostname    = "bastion.shop.example"
  username    = "monitor"

  private_key_wo     = file("~/.ssh/uptimeify_monitor")
  secrets_wo_version = 1
}

# Port reachability only, no credentials.
resource "uptimeify_ssh_monitor" "port_only" {
  customer_id = 12
  name        = "Bastion port"
  hostname    = "bastion.shop.example"
  check_mode  = "tcp"
}

# SSH must only be reachable through the VPN: alert when the port is open from outside.
resource "uptimeify_ssh_monitor" "must_be_closed" {
  customer_id    = 12
  name           = "Bastion must be closed"
  hostname       = "bastion.shop.example"
  check_mode     = "tcp"
  expected_state = "down"
}
