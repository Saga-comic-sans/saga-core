# Federated learning demo rows

`make trainer-sim` writes the synthetic CSVs here (`node-a.csv`, `node-b.csv`, `node-c.csv`,
`network_test.csv`). They are not committed: without them the seeder leaves the federated
tables empty and logs nothing to train.
