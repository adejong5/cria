# Grocery lists

<Status milestone="backend" />

Each store is its own list inside a **Grocery stores** group, one list per store you shop at.

## Store department order

For each store, you save its departments or aisles in the order you walk them: Produce, Bakery, Deli, Dairy, Frozen and so on. You set the order once per store.

A store has up to 100 departments, each with its own name. Anyone who can edit the list can change them. Duplicating a store's list copies its departments too.

Open a store's list and sort it by **Department**. Items gather under their department in the order you saved, and checked items drop to the bottom.

## Cria remembers where things go

<Status milestone="ai" />

When you add an item, by typing or by voice, Cria picks its department from that store's list. It remembers the choice for that item, so "milk" is always Dairy without asking again.

Got one wrong? Move the item to the right department once, and Cria keeps your correction.

Each store remembers on its own, and the way you write an item doesn't matter: "Eggs", "eggs" and "egg" are the same item. Deleting a department also forgets the items that were in it. A store remembers its last 2,000 items.
