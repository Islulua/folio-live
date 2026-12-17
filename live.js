<script>
(()=>{
 if(parent===window)return
 let scheduled=false
 function remember(){
   scheduled=false
   const anchor=[...document.querySelectorAll('h1[id],h2[id],h3[id]')].reverse().find(e=>e.getBoundingClientRect().top<=60)
   parent.postMessage({folio:true,y:scrollY,id:anchor?.id,offset:anchor?.getBoundingClientRect().top},'*')
 }
 addEventListener('scroll',()=>{if(!scheduled){scheduled=true; requestAnimationFrame(remember)}},{passive:true})
 addEventListener('message',({source,data})=>{
   if(source!==parent||!data?.restore)return
   const el=data.id&&document.getElementById(data.id)
   scrollTo({top:el?scrollY+el.getBoundingClientRect().top-data.offset:data.y,behavior:'instant'})
 })
})()
</script>
