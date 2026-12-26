;(() => {
  const dialog = $('financeDialog')
  const costs = [
    ['BaseCost','Install + inverter $',0,100000], ['PanelCost','Per panel $',0,10000],
    ['StorageCost','Storage $/kWh',0,10000], ['MaintenancePct','O&M % of cost',0,100],
    ['Tariff','Avoided $/kWh',0,100], ['TariffGrowth','Tariff growth %',-20,30],
    ['Discount','Discount rate %',0,50], ['CostGrowth','Cost growth %',-20,30],
    ['PanelFade','PV loss %/yr',0,100],
    ['BatteryFade','Battery loss %/yr',0,100], ['BatteryLife','Battery life (yr)',1,25],
    ['BatteryPerKWh','New battery $/kWh',0,10000], ['InverterLife','Inverter life (yr)',1,25],
    ['InverterCost','New inverter $',0,100000]
  ]
  const funding = [
    ['GrantPct','Grant %',0,100], ['GrantAmount','Fixed grant $',0,2000000],
    ['PurchaseTaxPct','Purchase tax %',0,100], ['LoanPct','Financed share %',0,100],
    ['LoanRate','Annual interest %',0,100], ['LoanYears','Loan term (yr)',0,25],
    ['ExportPct','Surplus sold %',0,100], ['ExportTariff','Sale $/kWh',0,100],
    ['ExportGrowth','Sale price growth %',-20,30], ['ExportTaxPct','Sales revenue tax %',0,100]
  ]
  const fields = [...costs,...funding]
  function tab(fund) {
    $('costInputs').hidden = fund
    $('fundInputs').hidden = $('fundHelp').hidden = !fund
    $('costTab').setAttribute('aria-pressed',!fund)
    $('fundTab').setAttribute('aria-pressed',fund)
  }
  $('costTab').onclick = () => tab(false)
  $('fundTab').onclick = () => tab(true)
  for (const field of fields) {
    const [id,label,min,max] = field
    const group = funding.includes(field) ? 'fundInputs' : 'costInputs'
    const input = element(element($(group),'label',label),'input','')
    Object.assign(input,{type:'number',id,min,max,step:id.endsWith('Life')||id==='LoanYears'?1:'any',required:true})
  }
  let report, index, request, delay
  const money = n => n.toLocaleString('en-US',{style:'currency',currency:'USD',maximumFractionDigits:0})
  const years = n => n == null ? 'Over 25 yr' : n.toFixed(2)+' yr'
  const price = n => n == null ? '—' : '$'+n.toFixed(3)
  const columns = [
    ['Year','Year'],['PanelPct','PV %'],['UsableKWh','Usable battery kWh'],
    ['Generated','Generated kWh'],['Delivered','Used kWh'],['Tariff','USD/kWh'],
    ['Savings','Savings $'],['Maintenance','O&M $'],['BatteryCost','Battery $'],
    ['InverterCost','Inverter $'],['Net','Net $'],['Discounted','Discounted $'],
    ['Balance','Balance $'],['PresentBalance','Present balance $'],
    ['Installation','System $'],['PurchaseTax','Purchase tax $'],['Grant','Grant $'],
    ['LoanDraw','Loan drawn $'],['Principal','Principal $'],['Interest','Interest $'],
    ['Payment','Debt service $'],['Debt','Debt remaining $'],['Surplus','Surplus kWh'],
    ['Exported','Sold kWh'],['ExportPrice','Sale $/kWh'],['Revenue','Sales $'],['ExportTax','Sales tax $']
  ]

  function chart(rows) {
    const values = rows.flatMap(r => [r.Balance,r.PresentBalance])
    const low = Math.min(0,...values), high = Math.max(0,...values) || (low===0 ? 1 : 0)
    const x = i => 82+19*i
    const y = v => 16+130*(high-v)/(high-low)
    let svg = '<svg viewBox="0 0 572 180" role="img" aria-label="Cumulative cash flow in USD by year" fill="#546b60" font-size="12">'
    for (const v of new Set([high,0,low])) {
      if (v && Math.abs(y(v)-y(0))<14) continue
      svg += `<path d="M80 ${y(v)}H560" stroke="${v?'#e1e9e3':'#97a79d'}"/><text x="74" y="${y(v)+4}" text-anchor="end">${v.toLocaleString('en-US',{notation:'compact'})}</text>`
    }
    for (let i=0;i<=25;i+=5) svg += `<text x="${x(i)}" y="168" text-anchor="middle">${i}</text>`
    for (const [key,color,dash] of [['Balance','#157357','none'],['PresentBalance','#ad6016','6 3']]) {
      const points = rows.map(r => x(r.Year)+','+y(r[key])).join(' ')
      svg += `<polyline fill="none" stroke="${color}" stroke-width="2.6" stroke-dasharray="${dash}" points="${points}"/>`
    }
    $('cashChart').innerHTML = svg+'</svg>'
  }

  function show() {
    $('financeOptions').replaceChildren()
    report.Systems.forEach((s,i) => {
      const btn = element($('financeOptions'),'button',names[i])
      element(btn,'b','NPV '+money(s.NPV))
      btn.setAttribute('aria-pressed',i===index)
      btn.onclick = () => { index=i; show() }
    })
    const s = report.Systems[index]
    $('financeSite').textContent = locationLabel(params())+' · '+s.Panels+' panels · '+s.Battery+' kWh battery · '+money(s.Cost)+' system cost'+(s.Cost>params().Budget?' · Over project budget':'')
    const start = s.Years[0]
    $('fundSummary').replaceChildren()
    const detail = amount => amount.toLocaleString('en-US',{style:'currency',currency:'USD'})
    for (const [label,value] of [
      ['Owner upfront',money(s.Equity)],['Grant',money(start.Grant)],['Loan',money(start.LoanDraw)],
      ['Monthly payment',detail(s.MonthlyPayment)],['Total interest',money(s.TotalInterest)],['Total taxes',money(s.TotalTax)],
      ['Sold over 25 yr',fmt(s.TotalExported)+' kWh'],['Gross sales',money(s.TotalRevenue)],['After sales tax',money(s.TotalRevenue-(s.TotalTax-start.PurchaseTax))]
    ]) element(element($('fundSummary'),'div',label),'b',value)
    const payback = value => s.Equity ? years(value) : 'N/A'
    $('metrics').replaceChildren()
    for (const [label,value] of [
      ['Payback',payback(s.Payback)],['Discounted payback',payback(s.DiscountedPayback)],
      ['25-year ROI',s.ROI==null?'N/A':s.ROI.toFixed(1)+'%'],['Net present value',money(s.NPV)],
      ['LCOE / kWh',price(s.LCOE)],['Cost / used kWh',price(s.DeliveredCost)]
    ]) element(element($('metrics'),'div',label),'b',value)
    chart(s.Years)
    const end = s.Years[25]
    $('wear').textContent = 'Year 25 · '+end.PanelPct.toFixed(1)+'% PV output retained · '+fmt(end.Generated)+' kWh generated · '+end.UsableKWh.toFixed(2)+' kWh usable storage'
    $('flows').replaceChildren()
    const header = $('flows').createTHead().insertRow()
    for (const [,title] of columns) element(header,'th',title)
    const body = $('flows').createTBody()
    for (const row of s.Years) {
      const tr = body.insertRow()
      for (const [key] of columns) tr.insertCell().textContent = row[key].toLocaleString('en-US',{maximumFractionDigits:key==='Tariff'||key==='ExportPrice'?5:2})
    }
  }

  $('cashCSV').onclick = () => {
    const csv = [columns.map(c=>c[1]),...report.Systems[index].Years.map(row=>columns.map(([key])=>row[key]))]
    const link = document.createElement('a')
    link.href = URL.createObjectURL(new Blob([csv.map(r=>r.join(',')).join('\r\n')],{type:'text/csv'}))
    link.download = 'solarmap-'+names[index]+'-25y.csv'
    link.click()
    setTimeout(()=>URL.revokeObjectURL(link.href),1000)
  }

  function calculate(settings, initialize=false) {
    clearTimeout(delay)
    request?.abort()
    const {signal} = request = new AbortController()
    $('applyFinance').disabled = true
    $('projection').inert = true
    if (initialize) $('projection').hidden = true
    $('rates').inert = initialize
    let error = ''
    if (settings===false) error = 'Check the highlighted values in both tabs.'
    else if (settings && settings.BaseCost + settings.PanelCost < 1) error = 'Installation plus one panel must cost at least $1.'
    else if (settings?.LoanPct>0 && !settings.LoanYears) error = 'Set a loan term of 1–25 years under Funding & grid.'
    $('rateError').textContent = error
    $('financeStatus').textContent = error ? '' : 'Simulating 25 years…'
    if (error) return
    delay = setTimeout(async()=>{
      try {
        const res = await fetch('/api/v1/finance',{method:'POST',signal,headers:{'Content-Type':'application/json'},
          body:JSON.stringify({...params(),Finance:settings})})
        if (!res.ok) throw Error()
        const data = await res.json()
        if (signal.aborted) return
        report = data
        if (initialize) for (const [id] of fields) $(id).value = data.Assumptions[id]
        show()
        $('financeStatus').textContent = ''
        $('projection').inert = false
        $('applyFinance').disabled = $('projection').hidden = false
      } catch {
        if (!signal.aborted) $('financeStatus').textContent = 'Calculation failed. Check settings and retry.'
      } finally {
        if (!signal.aborted) $('rates').inert = false
      }
    },initialize?0:250)
  }
  $('assumptions').onsubmit = e => e.preventDefault()
  $('assumptions').oninput = () => calculate($('assumptions').checkValidity() && Object.fromEntries(fields.map(([id])=>[id,+$(id).value])))
  $('defaultRates').onclick = () => calculate(null,true)
  $('openFinance').onclick = () => {
    tab(false)
    index = selected
    $('ledger').open = false
    $('financeSite').textContent = locationLabel(params())
    calculate(finance,true)
    dialog.showModal()
    dialog.scrollTop = 0
  }
  $('closeFinance').onclick = () => dialog.close()
  dialog.onclose = () => { clearTimeout(delay); request?.abort() }
  $('applyFinance').onclick = () => {
    finance = report.Assumptions
    save()
    dialog.close()
  }
})()
