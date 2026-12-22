# Grocery lists

<Status milestone="frontend" />

Each store is its own list inside a **Grocery stores** group, one list per store you shop at. A list becomes a store when you give it departments.

## Store department order

For each store, you save its departments or aisles in the order you walk them: Produce, Bakery, Deli, Dairy, Frozen and so on. You set the order once per store.

Choose **Departments…** in the **⋯** menu beside the list in the sidebar, or the **Departments…** button above a list that is shown by department.

- **Add** puts a new department last.
- The up and down buttons beside a department move it one place. They work with a keyboard and by touch. With a mouse you can also drag a department to its place.
- **Rename** changes its name.
- **Delete…** asks first. The department's items stay on the list, in no department.

A store has up to 100 departments, each with its own name. Anyone who can edit the list can change them. Duplicating a store's list copies its departments too.

## Shopping

Open a store's list and sort it by **Department**. The first department you add chooses this order for you. Other people, and your other devices, choose it once in **Sort**.

- Items gather under their department in the order you saved. Items in no department come last.
- A department with nothing to get isn't shown.
- Checked items drop to the bottom, under **Checked off**, where a slip is put right by unchecking it. **Hide**, beside that heading, puts them out of sight, and **Show** brings them back; your choice is kept on this device, for every store.
- The whole list is loaded, and the rows are large, to tap with one hand.

Each item has its department beside it. Choose another one there to move the item. A task's panel has the same choice, under **Department**.

## Cria remembers where things go

When you add an item to a store, Cria puts it under the department an item of that name was last put in: move "milk" to Dairy once, and the next "milk" lands there by itself. An item the store hasn't seen before goes to **No department** until you place it.

Got one wrong? Move the item to the right department once, and Cria keeps your correction.

Each store remembers on its own, and the way you write an item doesn't matter: "Eggs", "eggs" and "egg" are the same item. Deleting a department also forgets the items that were in it. A store remembers its last 2,000 items.

## Items the store hasn't seen

<Status />

On a server with a [language model](/guide/voice-and-ai), an item the store hasn't seen doesn't wait for you: the model picks one of that store's departments for it. The item shows at once under **No department** and moves to its department a few seconds later.

- The model can only pick a department the store has. When none fits, or the item is no grocery, it stays in **No department**.
- What you choose always wins. Move an item yourself, also while the model is still picking, and it stays where you put it. The store remembers your choice for the next time.
- Without a language model, or when it doesn't answer, nothing changes: the item waits in **No department** for you to place it.
