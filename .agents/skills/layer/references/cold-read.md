# Cold-reader tasks — layer

A reader who has not seen the page performs these with only `SKILL.md` and the references it names. Each task names the reference its answer must come from.

1. **Author a minimal candy.** Create `candy/demo/charly.yml` with a `description:` and a plan that writes one file and asserts it exists. Say which verb you chose and which reference settled it.
2. **Choose the right verb.** Decide between `copy:`, `content:` and `extract:` for (a) a released archive and (b) a literal config file, and quote the sentence that decided it.
3. **Resolve a variable.** Author a step whose path is resolved by the host rather than hard-coded, and say where the resolution happens (`references/substitution-and-order.md`).
4. **Declare a service port.** Add a service and the port it answers on, and say where each is declared and why a command line does not declare it (`references/service.md`, `references/storage-and-network.md`).
5. **Find the failure.** Given a `charly box validate` error naming an unknown key, say which reference lists the valid keys and what the fix is (`references/fields-and-package.md`).
