let workspace, editing = -1, scenario = 0

async function api(path, method = 'GET', payload) {
  let id = localStorage.getItem('solar-workspace')
  if (!id) {
    id = Array.from(crypto.getRandomValues(new Uint8Array(32)), v => v.toString(16).padStart(2,'0')).join('')
    localStorage.setItem('solar-workspace', id)
  }
  const res = await fetch('/api/v1/' + path, {
    method, headers: {'Content-Type':'application/json','X-Workspace':id},
    body: JSON.stringify(payload)
  })
  if (res.status===502) throw Error('ERA5 unavailable for a saved site. Retry later.')
  if (!res.ok) throw Error(res.status === 409
    ? 'Projects changed in another tab. Reload before editing.'
    : 'Unable to process request. Check server and project settings.')
  return res.json()
}

function notice(message = '') {
  $('notice').hidden = !message
  $('notice').textContent = message
}
function page(portfolio) {
  notice()
  $('portfolio').hidden = !portfolio
  $('planner').hidden = portfolio
  $('plannerTab').setAttribute('aria-pressed', !portfolio)
  $('projectsTab').setAttribute('aria-pressed', portfolio)
  $('reset').hidden = portfolio
  $('print').disabled = !portfolio && $('savePlan').disabled
  window.scrollTo(0,0)
}
function edit(index) {
  editing = index
  const project = workspace?.Projects[index]
  $('heading').textContent = project?.Name || 'Solar planner'
  $('savePlan').textContent = project ? 'Update project' : '+ Save project'
  if (project) {
    const p = project.Params
    devices = p.Devices || []
    finance = p.Finance || null
    mount = p.Mount || {}
    blocks = p.Blocks || []
    point = p.Location || null
    footprint = p.Footprint || null
    $('city').selectedIndex = p.City
    $('profile').value = p.Profile
    $('budget').value = p.Budget
    $('load').value = p.Load
    $('storm').checked = p.Storm
    $('date').valueAsNumber = Date.UTC(2023,0,p.Day)
    selected = project.Selected
    update()
  }
  page(false)
}
$('plannerTab').onclick = () => page(false)
$('projectsTab').onclick = () => page(true)
$('newPlan').onclick = () => {
  edit(-1)
  document.querySelectorAll('aside input, aside select').forEach(el => {
    if (!el.closest('#planner')) return
    if (el.tagName === 'SELECT') el.selectedIndex = 0
    else if (el.type === 'checkbox') el.checked = false
    else el.value = el.defaultValue
  })
  selected = 1
  devices = []
  finance = null
  mount = {}
  blocks = []
  point = null
  footprint = null
  update()
}
$('savePlan').onclick = () => {
  if (!workspace) return notice('Workspace unavailable. Reload the page.')
  if (editing < 0 && workspace.Projects.length >= 30) return notice('Limit of 30 projects reached.')
  const previous = workspace.Projects[editing]
  $('name').value = previous?.Name || ''
  $('people').value = previous?.People || ({school:200,home:4,farm:10})[$('profile').value]
  $('error').textContent = ''
  $('editor').showModal()
}
$('cancel').onclick = () => $('editor').close()

async function persist(projects) {
  workspace = await api('workspace','PUT',{Revision:workspace.Revision,Projects:projects})
  clearImpact()
}
$('projectForm').onsubmit = async e => {
  e.preventDefault()
  const list = [...workspace.Projects]
  const index = editing < 0 ? list.length : editing
  list[index] = {Name:$('name').value.trim(),People:+$('people').value,Selected:selected,Params:params()}
  $('submitPlan').disabled = true
  try {
    await persist(list)
    $('editor').close()
    edit(index)
    page(true)
  } catch (e) { $('error').textContent = e.message }
  finally { $('submitPlan').disabled = false }
}

function element(parent, tag, text) {
  const node = document.createElement(tag)
  node.textContent = text
  parent.append(node)
  return node
}

function drawProjects(allocation) {
  const box = $('projects')
  box.replaceChildren()
  $('allocate').disabled = !workspace.Projects.length
  if (!workspace.Projects.length) {
    element(box,'h2','Your first site starts here')
    element(box,'p','Save a plan in the planner, then compare funding choices here.')
  }
  workspace.Projects.forEach((project,i) => {
    const {Params:p, Name, People} = project
    const row = element(box,'article','')
    const heading = element(row,'div','')
    heading.className = 'bar'
    element(heading,'h2',Name)
    element(heading,'button','Open').onclick = () => edit(i)
    element(heading,'button','Delete').onclick = async () => {
      if (!confirm('Delete '+Name+'?')) return
      try {
        await persist(workspace.Projects.filter((_,index)=>index!==i))
        if (editing === i) { editing=-1; $('heading').textContent='Solar planner'; $('savePlan').textContent='+ Save project' }
        if (editing>i) editing--
      } catch (e) { notice(e.message) }
    }
    element(row,'p',[locationLabel(p),p.Profile,People+' people',p.Load+' kWh/day',usd(p.Budget)+' cap',p.Location&&!p.Location.Historical?'Solar estimate':'ERA5 2023',p.Storm?'Cloud test':'Normal'].join(' · '))
    if(p.Mount?.Tilt) element(row,'p',mountLabel(p.Mount))
    if(p.Footprint) element(row,'p','Site outline · '+p.Footprint.Vertices.length+' corners')
    if (!allocation) return
    const found = allocation.Funded.find(f=>f.Index===i)
    if (!found) return element(row,'p','Not funded under these constraints')
    row.className='funded'
    element(row,'b',names[found.Tier]+' · '+usd(found.Cost)+' · '+found.Coverage.toFixed(2)+'% covered')
    element(row,'p',found.Panels+' panels · '+found.Battery+' kWh battery')
  })
}

function clearImpact() {
  scenario++
  $('impactSummary').replaceChildren()
  if (workspace) drawProjects()
}
$('fund').oninput = clearImpact
$('fund').onsubmit = async e => {
  e.preventDefault()
  const id = ++scenario
  const Budget = +$('total').value
  $('allocate').disabled = true
  notice()
  $('impactSummary').textContent='Comparing sites…'
  try {
    const a = await api('impact','POST',{Budget,Minimum:+$('floor').value,Revision:workspace.Revision})
    if (id!==scenario) return
    $('impactSummary').textContent = fmt(a.People)+' people · '+a.Funded.length+' sites funded · '+usd(a.Cost)+' spent · '+usd(Budget-a.Cost)+' left'
    drawProjects(a)
  } catch(e) {
    if (id===scenario) { clearImpact(); notice(e.message) }
  }
}
$('allocate').disabled = true
api('workspace').then(data=>{workspace=data;drawProjects()}).catch(e=>notice(e.message))
