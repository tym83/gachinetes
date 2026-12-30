# Gachinetes Lab

This application serves six exercises that run the code of Gachinetes in the browser. Each one has a goal and a button that checks the state you have reached.

| Exercise | What you do | Whose code it runs |
|---|---|---|
| Rewind and undelete | Bring a deleted namespace back as it was before a bad change | `pkg/tape`, which gachi-tape and gachictl use |
| The bout | Find the field two controllers fight over, and end the fight | the referee, `pkg/wrestling` |
| The belt | Write a BeltPolicy that says who may change which field | `pkg/belts` |
| The tag team | Make two training jobs go in whole or not at all | the TagTeam plugin of gachi-scheduler |
| Three hundred bucks | Fit a deployment into the monthly budget of its namespace | `pkg/bucks` |
| Aniki's advice | Work through what the mentor finds in a manifest | `pkg/aniki` |

The code is compiled to WebAssembly. The store, the controllers, and the nodes around it are simulated in the browser tab. The pages load nothing from other hosts, and your progress stays in your browser.

With an empty `host` the labs are reached through the Service `gachinetes-lab-<name>`. Set `host` to publish them through an Ingress; `tls` then asks cert-manager for a certificate.
