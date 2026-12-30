# Gachinetes Handbook

This application serves the documentation of Gachinetes in your tenant: the overview, the design behind each feature, and the guides to the applications of this catalog.

With an empty `host` the handbook is reached through the Service `gachinetes-handbook-<name>`. Set `host` to publish it through an Ingress; `tls` then asks cert-manager for a certificate. The image also contains the labs, because the two link to each other.
