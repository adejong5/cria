<template>
	<CMenu
		v-if="list && items.length"
		:label="`More for ${list.title}`"
		:items="items"
		align="end"
		@choose="act"
	/>
	<!-- Made when they are first wanted: most visits to a list change nothing about it. -->
	<ListDialog
		v-if="ever.edit"
		v-model:open="editing"
		:list="list"
		:tree="tree"
	/>
	<ShareListDialog
		v-if="ever.share"
		v-model:open="sharing"
		:list="list"
	/>
	<DepartmentsDialog
		v-if="ever.departments && list"
		v-model:open="storing"
		:list="list"
	/>
	<DeleteListDialog
		v-if="ever.delete"
		v-model:open="deleting"
		:node="node"
		@deleted="leave"
	/>
</template>

<script setup lang="ts">
import {computed, nextTick, reactive, type Ref, ref, shallowRef, watch} from 'vue'
import {useRouter} from 'vue-router'
import {useSession} from '@/auth/session'
import {useLists} from '@/client/queries/lists'
import DepartmentsDialog from '@/components/departments/DepartmentsDialog.vue'
import DeleteListDialog from '@/components/lists/DeleteListDialog.vue'
import ListDialog from '@/components/lists/ListDialog.vue'
import ShareListDialog from '@/components/lists/ShareListDialog.vue'
import CMenu from '@/components/ui/CMenu.vue'
import {useScreen} from '@/layouts/screen'
import {useArchiveList} from '@/lists/saving'
import {type ListAction, menuEntries} from '@/lists/menu'
import {buildTree, findNode, type List, type ListNode, withoutInbox} from '@/lists/tree'

// What can be done with the list that is looked at, beside its name: the
// same as its menu in the list of lists has, without the moving, which
// needs the other lists in sight. A phone shows no list of lists beside a
// list, so this is where it is changed from there.

const props = defineProps<{
	/** The list's id. The list itself is looked up: the menu outlives it. */
	id: number
}>()

const router = useRouter()
// The page that is looked at, also behind a task's panel.
const screen = useScreen()
const ever = reactive({edit: false, share: false, departments: false, delete: false})
const {user} = useSession()
const lists = useLists()
// The list as it was last seen. Archived or deleted, it is gone from the
// lists at once, and the menu has still to say what came of it and to
// leave the page: so it is there for as long as the page asks for this id.
const last = shallowRef<List>()
const live = computed(() => lists.data.value?.find(each => each.id === props.id))
const list = computed(() => live.value ?? last.value)
watch(list, now => {
	last.value = now
}, {immediate: true})

// Only the dialogs to edit and to delete want the lists as a tree, and
// most visits open neither.
const tree = computed(() => ever.edit || ever.delete ? withoutInbox(buildTree(lists.data.value ?? []), user.value?.settings?.default_project_id) : [])
// A list that was just deleted is no longer in the tree: the dialog keeps what it was opened with.
const node = shallowRef<ListNode>()

// Offered for the list as it is now: one that is gone (deleted elsewhere) has nothing to choose.
const items = computed(() => live.value ? menuEntries(live.value) : [])

const editing = ref(false)
const sharing = ref(false)
const storing = ref(false)
const deleting = ref(false)
const archive = useArchiveList()

/**
 * A list that is gone can't stay open: on to all the lists. Not for
 * someone who has gone elsewhere while the server was asked: the answer
 * comes after this menu is gone, and takes nobody off another page.
 */
function leave(id: number): void {
	if (screen.value.name === 'list' && Number(screen.value.params.id) === id) {
		void router.replace({name: 'lists'})
	}
}

/** Makes a dialog, and opens it once it is there: it fills itself in when it is opened. */
async function show(which: keyof typeof ever, open: Ref<boolean>): Promise<void> {
	ever[which] = true
	await nextTick()
	open.value = true
}

function act(action: ListAction): void {
	switch (action) {
		case 'edit':
			void show('edit', editing)
			break
		case 'departments':
			void show('departments', storing)
			break
		case 'share':
			void show('share', sharing)
			break
		case 'archive':
			// Left once the server has taken it: a list it won't archive
			// is put back, and whoever asked is still on its page.
			if (list.value) {
				const {id} = list.value
				void archive(list.value).then(done => done && leave(id))
			}
			break
		case 'delete':
			// Set before the list is looked for: the tree is only built once a dialog wants it.
			ever.delete = true
			node.value = findNode(tree.value, props.id)
			// A list that is gone from the lists meanwhile has nothing to delete.
			if (node.value) {
				void show('delete', deleting)
			}
			break
	}
}
</script>
