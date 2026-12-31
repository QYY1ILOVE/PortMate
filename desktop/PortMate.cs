using System;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Linq;
using System.Text;
using System.Web.Script.Serialization;
using System.Windows.Forms;

class GamePort{
    public string Key,Name,Proto,Address,Hint;
    public int Port,PID;
    public bool New,Allowed;
}
class Adapter{
    public int Index;
    public string Name;
    public override string ToString(){return Index==0?Name:Name+"   (#"+Index+")";}
}
class Reply{
    public Adapter[] adapters;
    public int route;
    public string mode,info,until,entry,error;
    public int count,failed;
    public string log,protocol,hostHint,outbound,reach,advice;
    public bool checking,publicIPv6;
    public ulong sent,received;
    public bool testing,plain;
    public long seconds;
    public ulong tx,rx;
    public double upRate,downRate,hourly;
    public int alert;
    public GamePort[] rows;
    public string[] ips,ipLabels,bindings;
}
class Engine : IDisposable {
    Process core;
    string path,digest;
    public readonly string SessionId=Guid.NewGuid().ToString("N");
    public int Id {get{return core.Id;}}
    JavaScriptSerializer json=new JavaScriptSerializer();
    public Engine(){
        var name="PortMate-"+Guid.NewGuid().ToString("N")+".exe";
        try{
            FileStream file;
            path=Path.Combine(Path.GetTempPath(),name);
            try{file=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None);}
            catch(UnauthorizedAccessException){
                path=Path.Combine(Application.StartupPath,name);
                file=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None);
            }
            using(var output=file)
            using(var input=typeof(Engine).Assembly.GetManifestResourceStream("core"))
                {
                    input.CopyTo(output);
                    input.Position=0;
                    using(var hash=System.Security.Cryptography.SHA256.Create())
                        digest=BitConverter.ToString(hash.ComputeHash(input)).Replace("-","");
                }
            core=Process.Start(new ProcessStartInfo(path,"--desktop"){
                UseShellExecute=false,CreateNoWindow=true,RedirectStandardInput=true,
                RedirectStandardOutput=true,StandardOutputEncoding=Encoding.UTF8
            });
        }catch{Dispose();throw;}
    }
    public Reply Call(string op,GamePort game=null,string ip=null,string invitation=null,int port=0,bool plain=false,int limit=0,int route=0){
        var body=json.Serialize(new{Op=op,Key=game==null?"":game.Key,IP=ip,Invite=invitation,Port=port,Plain=plain,Limit=limit,Route=route});
        var bytes=Encoding.UTF8.GetBytes(body+"\n");
        var stream=core.StandardInput.BaseStream;
        stream.Write(bytes,0,bytes.Length);stream.Flush();
        var line=core.StandardOutput.ReadLine();
        if(line==null)throw new IOException("联机服务已停止，请重新打开程序。");
        var d=json.Deserialize<Reply>(line);
        if(d.error!=null)throw new Exception(d.error);
        return d;
    }
    public Process AllowRoom(int port){
        if(port<1024 || port>65535 || core.HasExited)throw new Exception("请检查房间端口");
        string script;
        using(var reader=new StreamReader(typeof(Engine).Assembly.GetManifestResourceStream("firewall")))
            script="$engineId="+core.Id+"; $session='"+SessionId+"'; $digest='"+digest+"'; "+reader.ReadToEnd();
        string ps=Path.Combine(Environment.SystemDirectory,@"WindowsPowerShell\v1.0\powershell.exe");
        return Process.Start(new ProcessStartInfo(ps,"-NoProfile -NonInteractive -EncodedCommand "+Convert.ToBase64String(Encoding.Unicode.GetBytes(script))){
            Verb="runas",UseShellExecute=true,WindowStyle=ProcessWindowStyle.Hidden
        });
    }
    public void Dispose(){
        if(core!=null){
            try{core.StandardInput.Close();if(!core.WaitForExit(1600))core.Kill();}catch{}
            core.Dispose();
        }
        try{File.Delete(path);}catch(IOException){}catch(UnauthorizedAccessException){}
    }
}
class PortMate:Form{
    readonly Engine core;
    readonly Timer pulse=new Timer{Interval=3000};
    readonly Panel page=new Panel{Bounds=new Rectangle(32,84,840,510)};
    readonly Color bg=Art.Hex("F4F7FC");
    Label network,stats,notice,duration,flow,totals,warning;
    System.Threading.EventWaitHandle gate;
    DateTime approvedAt;
    TextBox logBox;
    ActionButton testButton;
    string previousLog="";
    Process guard;
    int guardPort;
    string[] ips=new string[0];
    GamePort selected;
    bool live,waiting;
    Action refresh;
    int ticks;
    static Font F(int size,bool bold=false){
        return new Font("Microsoft YaHei UI",size,bold?FontStyle.Bold:FontStyle.Regular,GraphicsUnit.Pixel);
    }
    Label L(Control p,string text,int x,int y,int w,int h,int size=15,string color="182744",bool bold=false){
        var label=new Label{Text=text,Font=F(size,bold),AutoEllipsis=true,BackColor=Color.Transparent,ForeColor=Art.Hex(color),
            TextAlign=ContentAlignment.MiddleLeft,UseMnemonic=false,Bounds=new Rectangle(x,y,w,h)};
        p.Controls.Add(label);return label;
    }
    void Safe(Action fn){
        try{fn();}catch(Exception ex){MessageBox.Show(this,ex.Message,"PortMate · 操作提示",MessageBoxButtons.OK,MessageBoxIcon.Information);}
    }
    ActionButton B(Control p,string text,int x,int y,int w,Action click,bool primary=false,int h=44){
        var b=new ActionButton{Text=text,Font=F(15,true),Bounds=new Rectangle(x,y,w,h),Primary=primary};
        b.Click+=(s,e)=>Safe(click);p.Controls.Add(b);return b;
    }
    Surface Card(int x,int y,int w,int h){
        var s=new Surface{Bounds=new Rectangle(x,y,w,h)};page.Controls.Add(s);return s;
    }
    Label routeLabel;
    string chosenAdapter;
    GamePort confirmingGame;
    void Clear(){
        confirmingGame=null;
        EndApproval();waiting=false;refresh=null;stats=null;
        while(page.Controls.Count>0)page.Controls[0].Dispose();
    }
    void Heading(string title,string sub){
        Clear();
        L(page,title,0,0,695,40,26,"182744",true);
        L(page,sub,0,43,745,26,14,"5C6C86");
        B(page,"返回首页",724,3,116,Home);
    }
    PortMate(Engine engine){
        core=engine;
        Text="PortMate   ·   游戏联机助手";
        StartPosition=FormStartPosition.CenterScreen;
        BackColor=bg;ClientSize=new Size(904,637);MaximizeBox=false;
        FormBorderStyle=FormBorderStyle.FixedSingle;AutoScaleMode=AutoScaleMode.None;
        Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);
        var logo=new PictureBox{Image=Icon.ToBitmap(),SizeMode=PictureBoxSizeMode.Zoom,Bounds=new Rectangle(33,23,36,36)};
        Controls.Add(logo);Controls.Add(page);
        L(this,"PortMate",78,16,142,46,25,"182744",true);
        B(this,"网络检测",326,20,102,ShowNetwork,false,40);
        network=L(this,"正在检查网络",434,22,322,36,13,"416182");
        network.TextAlign=ContentAlignment.MiddleRight;
        B(this,"防火墙",223,20,94,()=>ChoosePolicy(true),false,40);
        B(this,"使用帮助",766,20,106,HelpPage,false,40);
        L(this,"PortMate   /   0.4.5  Alpha      ·      Windows",32,595,355,28,12,"687895");
        routeLabel=L(this,"",304,595,568,28,12,"687895");
        routeLabel.TextAlign=ContentAlignment.MiddleRight;
        FormClosed+=(s,e)=>{EndApproval();if(guard!=null)guard.Dispose();};
        FormClosing+=(s,e)=>{if(live && !ConfirmStop())e.Cancel=true;};
        pulse.Tick+=(s,e)=>{
            try{
                var d=core.Call("status");
                if(live){
                    if(d.mode==null){previousLog=d.log;live=false;Home();notice.Text="会话已结束，可在使用帮助中查看上次日志。";}
                    else UpdateStats(d);
                }else if(waiting && refresh!=null)refresh();
                else if(++ticks%5==0)Network(core.Call("scan"));
            }catch(Exception ex){pulse.Stop();MessageBox.Show("与联机核心通信失败。请重新启动。\n"+ex.Message);}
        };
        Home();pulse.Start();
    }
    void Network(Reply d){
        var route=(d.adapters??new Adapter[0]).FirstOrDefault(n=>n.Index==d.route);
        chosenAdapter=route==null?"所选网卡已断开":route.ToString();
        routeLabel.Text="联机网卡   ·   "+chosenAdapter+"    /    网络检测中可切换";
        ips=d.ips??new string[0];
        network.Text="●   "+d.hostHint;
        network.ForeColor=Art.Hex(ips.Length>0?"087961":"416182");
    }
    void ShowNetwork(){
        using(var dlg=new Form{Text="PortMate · 网络检测",ClientSize=new Size(494,392),BackColor=bg,StartPosition=FormStartPosition.CenterParent,FormBorderStyle=FormBorderStyle.FixedDialog,MinimizeBox=false,MaximizeBox=false,AutoScaleMode=AutoScaleMode.None})
        using(var poll=new Timer{Interval=350}){
            var first=core.Call("network");
            var choices=new ComboBox{Bounds=new Rectangle(128,20,345,35),DropDownStyle=ComboBoxStyle.DropDownList,Font=F(15)};
            L(dlg,"联机网卡",22,16,100,38,16,"182744",true);
            dlg.Controls.Add(choices);
            choices.Items.AddRange(first.adapters);
            int current=Array.FindIndex(first.adapters,n=>n.Index==first.route);
            choices.SelectedIndex=current;
            L(dlg,live?"当前房间使用此网卡，结束会话后可切换。":"选择后立即生效，仅影响本次运行。指定网卡失败时不自动切换。",22,55,455,42,13,"586985");
            var card=new Surface{Bounds=new Rectangle(18,112,458,112)};
            dlg.Controls.Add(card);
            L(card,"公网 IPv6 地址",18,9,254,44,16,"182744",true);
            L(card,"IPv6 出站连通性",18,59,254,44,16,"182744",true);
            var address=L(card,"",274,9,163,44,16,"416182",true);
            var outbound=L(card,"",274,59,163,44,16,"416182",true);
            address.TextAlign=outbound.TextAlign=ContentAlignment.MiddleRight;
            var advice=L(dlg,"",21,228,454,56,15,"2358E9",true);
            L(dlg,"手动检测会连接公共节点。换网后请重新检测。",21,281,454,32,13,"586985");
            ActionButton check=null;
            Action<Reply> render=d=>{
                address.Text=d.publicIPv6?"已检测到":"未检测到";
                address.ForeColor=Art.Hex(d.publicIPv6?"087961":"586985");
                outbound.Text=d.outbound;
                outbound.ForeColor=Art.Hex(d.outbound=="正常"?"087961":d.outbound=="未连通"?"985514":"586985");
                advice.Text=d.advice;
                choices.Enabled=!live&&!d.checking;
                check.Enabled=!d.checking;
                check.Text=d.checking?"检测中…":d.outbound=="未检测"?"开始检测":"重新检测";
                poll.Enabled=d.checking;
            };
            check=B(dlg,"开始检测",20,325,293,()=>render(core.Call("ipv6check")),true);
            B(dlg,"关闭",327,325,147,()=>dlg.Close());
            poll.Tick+=(s,e)=>{poll.Stop();Safe(()=>render(core.Call("status")));};
            choices.SelectionChangeCommitted+=(s,e)=>Safe(()=>{
                try{
                    var selectedRoute=(Adapter)choices.SelectedItem;
                    var reply=core.Call("select",route:selectedRoute.Index);
                    current=choices.SelectedIndex;
                    render(reply);
                }catch{choices.SelectedIndex=current;throw;}
            });
            render(first);
            dlg.ShowDialog(this);
            if(!live){
                if(confirmingGame!=null&&current>=0&&first.adapters[current].Index!=first.route)Confirm();
                else Network(core.Call("scan"));
            }
        }
    }
    void Home(){
        pulse.Interval=3000;
        Clear();
        var hero=Card(0,0,840,160);hero.Banner=true;
        L(hero,"一起开一局",30,23,390,55,34,"FFFFFF",true);
        L(hero,"选好游戏，复制邀请，就能和好友联机。",32,84,460,32,16,"E2E9FF");
        var a=Card(0,180,410,225);
        var b=Card(430,180,410,225);
        L(a,"01    /    我是房主",24,16,345,30,14,"2358E9",true);
        L(a,"创建房间",24,53,360,39,24,"182744",true);
        L(a,"跟着提示开房，自动查找游戏端口。",24,98,371,30,15,"566781");
        B(a,"开始检测    →",24,153,362,()=>Detect(false),true,48);
        L(b,"02    /    我是玩家",24,16,345,30,14,"087961",true);
        L(b,"加入好友",24,53,360,39,24,"182744",true);
        L(b,"无需公网 IPv6，粘贴邀请即可测试。",24,98,375,30,15,"566781");
        B(b,"粘贴邀请    →",24,153,362,Join,false,48);
        var tool=Card(0,425,840,76);
        notice=L(tool,"已经在游戏里开好房间？可以直接查看正在使用的端口。",22,14,630,46,14,"415374");
        B(tool,"查看全部端口",660,16,158,()=>Detect(true));
        Network(core.Call("scan"));
    }
    void Detect(bool all){
        var first=core.Call(all?"reset":"before");Network(first);
        Heading(all?"选择游戏端口":"现在去游戏里创建房间",all?"请核对游戏进程。泰拉瑞亚选 TCP，Mayday 局域网模式选 UDP 7777。":"已记录当前端口。开房后回到这里，每 3 秒自动检查一次新增端口。");
        var card=Card(0,86,840,346);
        var query=new TextBox{Bounds=new Rectangle(115,22,262,32),Font=F(16)};
        L(card,"搜索进程",20,16,92,36,14,"51627C");card.Controls.Add(query);
        B(card,"刷新",391,14,88,()=>refresh());
        B(card,all?"重新检测":"查看全部端口",491,14,155,()=>Detect(!all));
        var count=L(card,"",653,15,166,40,14,"637594");count.TextAlign=ContentAlignment.MiddleRight;
        var table=new ListView{Bounds=new Rectangle(18,72,804,248),View=View.Details,FullRowSelect=true,HideSelection=false,
            MultiSelect=false,BorderStyle=BorderStyle.None,Font=F(15),ForeColor=Art.Hex("243655"),HeaderStyle=ColumnHeaderStyle.Nonclickable};
        table.Columns.Add("游戏 / 进程",248);table.Columns.Add("端口",100);table.Columns.Add("协议",85);
        table.Columns.Add("进程 ID",102);table.Columns.Add("识别线索",224);
        card.Controls.Add(table);
        var empty=L(card,"",30,135,780,88,16,"5C6C86");empty.TextAlign=ContentAlignment.MiddleCenter;empty.BringToFront();
        var help=L(page,"选择一条属于游戏的记录。",2,445,598,49,14,"586985");
        var next=B(page,"确认游戏    →",644,447,196,Confirm,true,48);next.Enabled=false;
        Action selection=()=>{
            selected=table.SelectedItems.Count==0?null:(GamePort)table.SelectedItems[0].Tag;
            next.Enabled=selected!=null && selected.Allowed;
            help.Text=selected==null?"只选确定属于游戏的端口，避免共享其他服务。":
                selected.Allowed?selected.Name+"   ·   "+selected.Proto+" "+selected.Port+"   ·   "+selected.Address:
                selected.Hint!=""?selected.Hint:"此地址或端口不支持共享。";
        };
        table.SelectedIndexChanged+=(s,e)=>selection();
        GamePort[] rows=first.rows??new GamePort[0];
        Action render=()=>{
            string key=selected==null?null:selected.Key;
            table.BeginUpdate();table.Items.Clear();
            foreach(var p in rows){
                if(!all&&!p.New)continue;
                if((p.Name+" "+p.Port+" "+p.PID+" "+p.Hint+" "+p.Proto).IndexOf(query.Text.Trim(),StringComparison.OrdinalIgnoreCase)<0)continue;
                string tag=p.Hint!=""?p.Hint:p.New?"开房后新增":"请核对进程";
                var item=new ListViewItem(new[]{p.Name,p.Port.ToString(),p.Proto,p.PID.ToString(),tag}){Tag=p};
                if(!p.Allowed)item.ForeColor=Art.Hex("818CA2");
                else if(p.Hint!="")item.ForeColor=Art.Hex("086D59");
                table.Items.Add(item);
                if(key==p.Key)item.Selected=true;
            }
            table.EndUpdate();selection();table.Visible=table.Items.Count!=0;
            empty.Visible=table.Items.Count==0;
            empty.Text=query.Text!=""?"没有匹配结果，请调整搜索词。":all?"没有找到端口，请打开游戏后刷新。":"等待游戏开房…\n如果游戏已开房，试试「查看全部端口」。";
            count.Text=table.Items.Count+" 项   ·   "+DateTime.Now.ToString("HH:mm:ss");
        };
        refresh=()=>{
            var d=core.Call("scan");Network(d);
            var found=d.rows??new GamePort[0];
            if(!rows.Select(p=>p.Key).SequenceEqual(found.Select(p=>p.Key))){rows=found;render();}
            else count.Text=table.Items.Count+" 项   ·   "+DateTime.Now.ToString("HH:mm:ss");
        };
        query.TextChanged+=(s,e)=>render();render();waiting=!all;
    }
    const string Ask="每次询问", Auto="自动临时放行", Manual="手动配置";
    static string PrefPath { get { return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"PortMate","firewall.txt"); } }
    string ReadPreference(){
        try{string v=File.ReadAllText(PrefPath);if(v==Auto||v==Manual)return v;}catch{}
        return Ask;
    }
    string ChoosePolicy(bool setup){
        using(var dlg=new Form{Text="PortMate · 房主防火墙",ClientSize=new Size(500,265),BackColor=bg,StartPosition=FormStartPosition.CenterParent,FormBorderStyle=FormBorderStyle.FixedDialog,MinimizeBox=false,MaximizeBox=false,AutoScaleMode=AutoScaleMode.None}){
            L(dlg,setup?"下次建房时如何处理防火墙？":"允许临时放行本房间吗？",20,12,460,40,20,"182744",true);
            L(dlg,"仅允许本房间程序、IPv6、TCP 端口和当前网络配置。关房后清理规则。授权助手保留至退出软件，首次放行需确认 Windows 管理员提示。",20,53,458,70,14,"415374");
            var choice=new ComboBox{Bounds=new Rectangle(23,134,450,32),DropDownStyle=ComboBoxStyle.DropDownList,Font=F(15)};
            dlg.Controls.Add(choice);choice.Items.AddRange(new[]{Auto,Manual});
            if(setup)choice.Items.Add(Ask);
            choice.SelectedItem=setup?ReadPreference():Auto;
            var remember=new CheckBox{Text="记住选择，否则下次继续询问",Font=F(14),Checked=false,Visible=!setup,Bounds=new Rectangle(20,195,250,42)};
            dlg.Controls.Add(remember);
            B(dlg,setup?"保存":"确认",360,195,115,()=>dlg.DialogResult=DialogResult.OK,true);
            B(dlg,"取消",271,195,82,()=>dlg.DialogResult=DialogResult.Cancel);
            if(dlg.ShowDialog(this)!=DialogResult.OK)return null;
            string result=choice.Text;
            if(setup||remember.Checked){
                Directory.CreateDirectory(Path.GetDirectoryName(PrefPath));
                File.WriteAllText(PrefPath,result);
            }
            return result;
        }
    }
    bool Risk(){
        return MessageBox.Show(this,"游戏内容、聊天、密码等可能被沿途人员读取。请勿输入敏感信息。邀请校验不能提供保密性。\n\n仅供可信好友排查连接问题，不保证改善连接。本次结束后恢复默认 TLS。\n\n确认接受风险，使用明文吗？","警告 · 本次游戏流量不加密",MessageBoxButtons.YesNo,MessageBoxIcon.Warning,MessageBoxDefaultButton.Button2)==DialogResult.Yes;
    }
    void EndApproval(){
        if(gate!=null){gate.Reset();gate.Dispose();gate=null;}
    }
    void StartHost(GamePort game,string ip,bool plain){
        if(plain&&!Risk())return;
        string policy=ReadPreference();
        if(policy==Ask)policy=ChoosePolicy(false);
        if(policy==null)return;
        Session(core.Call("host",game,ip,null,0,plain));
        if(policy==Auto)Allow(guardPort,true);
    }
    void StartJoin(string ip,string invite,int port){
        bool plain=invite.StartsWith("PX4-",StringComparison.Ordinal);
        if(plain&&!Risk())return;
        Session(core.Call("join",null,ip,invite,port,plain));
    }
    void Confirm(){
        var game=confirmingGame??selected;if(game==null)return;
        var scan=core.Call("scan");Network(scan);
        var choices=ips;
        Heading("确认分享的游戏","只有点击「创建邀请」后，才会开始对外监听。");
        confirmingGame=game;
        var c=Card(0,85,840,324);
        L(c,game.Name,25,20,777,42,22,"182744",true);
        L(c,game.Proto+"   /   "+game.Port+"       ·       进程 ID   "+game.PID,26,63,730,33,15,"596D8B");
        L(c,"房主 IPv6 地址   ·   同一网卡优先选普通地址",25,113,740,30,15,"243655",true);
        var box=new ComboBox{Bounds=new Rectangle(28,153,778,38),DropDownStyle=ComboBoxStyle.DropDownList,Font=F(17)};
        c.Controls.Add(box);box.Items.AddRange(scan.ipLabels??choices);if(choices.Length>0)box.SelectedIndex=0;
        L(c,ips.Length==0?"暂无可用的开房地址。仍可返回首页加入好友，或换网络后重新检查。":"请核对游戏进程。只向可信好友发送邀请，任何持有邀请的人都可以连接该服务。",25,202,785,59,15,"965515");
        L(c,"默认 TLS 1.3 加密   ·   请保持防火墙开启",25,267,430,34,14,"586985");
        var plain=new CheckBox{BackColor=Color.White,Text="明文兼容（仅本次，有泄露风险）",Font=F(14,true),ForeColor=Art.Hex("A24412"),Bounds=new Rectangle(506,264,310,40)};
        c.Controls.Add(plain);
        B(page,"网络检测",0,445,145,ShowNetwork);
        B(page,"创建邀请",630,445,210,()=>StartHost(game,choices[box.SelectedIndex],plain.Checked),true,48).Enabled=ips.Length>0;
    }
    void Join(){
        Heading("加入好友","客机无需公网 IPv6，直接用邀请测试。PM4- 加密，PX4- 明文。");
        var c=Card(0,85,840,328);
        L(c,"房间邀请",24,20,300,40,17,"182744",true);
        var code=new TextBox{Multiline=true,MaxLength=512,Font=F(16),Bounds=new Rectangle(27,80,785,99)};
        c.Controls.Add(code);B(c,"从剪贴板粘贴",633,16,179,()=>code.Text=Clipboard.GetText().Trim());
        L(c,"游戏内连接端口",24,196,246,38,15,"182744",true);
        var port=new NumericUpDown{Minimum=0,Maximum=65535,Value=7777,Bounds=new Rectangle(28,240,168,36),Font=F(17)};
        c.Controls.Add(port);
        L(c,"默认 7777。填 0 自动选择空闲端口，仅适用于能改端口的游戏。",214,232,592,48,14,"596D8B");
        L(page,"本机地址",0,442,95,46,14,"586985");
        var bind=new ComboBox{DropDownStyle=ComboBoxStyle.DropDownList,Font=F(16),Bounds=new Rectangle(97,452,175,32)};
        bind.Items.AddRange(core.Call("scan").bindings);bind.SelectedIndex=0;page.Controls.Add(bind);
        L(page,"默认回环地址，游戏拒绝时再切换。",283,442,330,46,14,"586985");
        B(page,"启动并测试连接",618,444,222,()=>StartJoin(bind.Text,code.Text.Trim(),(int)port.Value),true,48);
        code.Select();
    }
    void Session(Reply d,bool preview=false){
        Clear();live=true;
        routeLabel.Text="联机网卡   ·   "+chosenAdapter+"    /    结束会话后可切换";
        bool host=d.mode=="host";pulse.Interval=800;
        guardPort=0;
        L(page,host?"房间已创建":"加入好友  /  "+d.protocol,0,0,340,45,24,"182744",true);
        B(page,"结束会话",703,0,135,()=>{if(ConfirmStop()){
            EndApproval();previousLog=core.Call("stop").log;live=false;Home();
        }},false,41);
        var c=Card(0,57,840,142);
        L(c,host?"邀请仅私发给好友  ·  "+d.protocol:"在游戏中通过 IP 加入",18,8,460,33,15,"182744",true);
        var info=new TextBox{Text=d.info,ReadOnly=true,Multiline=true,Bounds=new Rectangle(21,50,588,65),Font=F(host?14:22),BackColor=Color.White};
        c.Controls.Add(info);
        ActionButton copy=null;
        copy=B(c,host?"复制邀请":"复制 IP 地址",624,15,195,()=>{
            Clipboard.SetText(host?d.info:d.info.Split(':')[0]);copy.Text="已复制";
        },true);
        if(host){
            guardPort=int.Parse(d.entry.Split(':').Last());
            B(c,"临时放行入站",624,76,195,()=>Allow(guardPort));
        }else{
            testButton=B(c,"重新测试",624,76,195,()=>UpdateStats(core.Call("probe")));
        }
        duration=L(page,"",330,0,365,41,14,"345779",true);
        stats=L(page,"",0,200,840,32,14,"345779",true);
        var usage=Card(0,235,840,94);
        flow=L(usage,"",14,4,651,31,14,"182744",true);
        totals=L(usage,"",14,34,650,27,14,"345779");
        L(usage,"含握手和测试，不含底层协议头、重传等，可能与运营商计费不同。",14,61,616,25,12,"637594");
        L(usage,"流量提醒",678,6,143,24,13,"415374",true);
        var limit=new ComboBox{Bounds=new Rectangle(680,33,140,30),DropDownStyle=ComboBoxStyle.DropDownList,Font=F(14)};
        usage.Controls.Add(limit);
        limit.Items.AddRange(new[]{"关闭","100 MB","500 MB","1 GB"});limit.SelectedIndex=0;
        limit.SelectionChangeCommitted+=(s,e)=>Safe(()=>{warning.Text="";UpdateStats(core.Call("limit",limit:new[]{0,100,500,1000}[limit.SelectedIndex]));});
        warning=L(usage,"",655,61,180,26,13,"B24716",true);
        var box=Card(0,336,840,169);
        L(box,"连接日志",16,6,113,41,17,"182744",true);
        L(box,"只记录阶段、耗时和流量，不含邀请或公网地址",128,7,453,41,13,"586985");
        logBox=new TextBox{ReadOnly=true,Multiline=true,WordWrap=true,ScrollBars=ScrollBars.Vertical,
            Bounds=new Rectangle(20,52,800,102),Font=F(14),BorderStyle=BorderStyle.None,BackColor=Color.White,ForeColor=Art.Hex("253D64")};
        box.Controls.Add(logBox);
        B(box,"复制日志",591,9,108,()=>CopyLog(logBox.Text),false,35);
        B(box,"保存日志",710,9,108,()=>SaveLog(logBox.Text),false,35);
        if(!host&&!preview)d=core.Call("probe");
        UpdateStats(d);
    }
    void Allow(int port,bool approved=false){
        if(gate!=null&&guard!=null&&!guard.HasExited){MessageBox.Show(GuardStatus());return;}
        string description="仅为当前联机核心、本机所选 IPv6 地址和 TCP "+port+" 添加临时入站放行。\n\n仅适用于当前网络配置文件。关房后自动清理，助手保留至退出本程序。首次申请需要在 Windows 管理员提示中确认。\n\n确定继续吗？";
        if(!approved&&MessageBox.Show(this,description,"临时放行本房间",MessageBoxButtons.YesNo,MessageBoxIcon.Question)!=DialogResult.Yes)return;
        EndApproval();
        gate=new System.Threading.EventWaitHandle(true,System.Threading.EventResetMode.ManualReset,@"Local\PortMate-"+core.SessionId+"-"+port);
        approvedAt=DateTime.UtcNow;
        try{
            if(guard==null||guard.HasExited){
                if(guard!=null)guard.Dispose();
                guard=core.AllowRoom(port);
            }
        }catch{guard=null;EndApproval();throw new Exception("未获管理员授权，房间仍保留。可手动放行或重试。");}
        UpdateStats(core.Call("status"));
    }
    string GuardStatus(){
        if(gate==null||guard==null)return "";
        string name="PortMate-Room-"+core.Id+"-"+guardPort;
        if(guard.HasExited)return guard.ExitCode==0?"临时放行守护已退出":"临时放行未完成，请检查系统权限";
        try{
            var t=Type.GetTypeFromProgID("HNetCfg.FwPolicy2");
            dynamic fw=Activator.CreateInstance(t);
            dynamic rule=fw.Rules.Item(name);
            if(rule.Enabled && rule.Action==1)return "本房间已添加临时放行";
        }catch{}
        return (DateTime.UtcNow-approvedAt).TotalSeconds>12?"未确认放行，请检查当前网络配置":"正在核对临时规则";
    }
    void CopyLog(string text){
        if(String.IsNullOrWhiteSpace(text))return;
        Clipboard.SetText("PortMate v0.4.5 Alpha\r\n"+text);
        MessageBox.Show(this,"日志已复制。请把双方日志一起发来排查。","PortMate");
    }
    void SaveLog(string text){
        using(var dlg=new SaveFileDialog{FileName="PortMate-"+DateTime.Now.ToString("yyyyMMdd-HHmmss")+".txt",Filter="文本日志|*.txt"}){
            if(dlg.ShowDialog(this)==DialogResult.OK)File.WriteAllText(dlg.FileName,"PortMate v0.4.5 Alpha\r\n"+text,Encoding.UTF8);
        }
    }
    static string SizeText(double bytes){
        if(bytes>=1e9)return (bytes/1e9).ToString("0.00")+" GB";
        if(bytes>=1e6)return (bytes/1e6).ToString("0.00")+" MB";
        if(bytes>=1e3)return (bytes/1e3).ToString("0.0")+" KB";
        return bytes.ToString("0")+" B";
    }
    void UpdateStats(Reply d){
        if(d.mode=="join"){
            testButton.Enabled=!d.testing;testButton.Text=d.testing?"测试中…":"重新测试";
            network.Text="●   "+d.reach;
        }else{
            network.Text="●   "+d.reach;
            if(gate!=null)network.Text+=" · "+GuardStatus();
        }
        network.ForeColor=Art.Hex("345779");
        duration.Text=(d.plain?"⚠ 明文 · 未加密":"TLS 1.3 加密")+"     "+TimeSpan.FromSeconds(d.seconds).ToString(@"hh\:mm\:ss");
        duration.ForeColor=Art.Hex(d.plain?"B33A12":"087961");
        stats.Text=String.Format("{0} 条游戏转发   ·   {1} 次失败   ·   {2} 到期     /     {3}",d.count,d.failed,d.until,d.mode=="host"?"本房间所有连接合计":"本次会话合计");
        flow.Text="↑ 上传 "+SizeText(d.upRate)+"/s      ↓ 下载 "+SizeText(d.downRate)+"/s      预计每小时 "+(d.seconds<5?"计算中":SizeText(d.hourly));
        totals.Text="总计 "+SizeText(d.tx+d.rx)+"      已发送 "+SizeText(d.tx)+"      已接收 "+SizeText(d.rx);
        if(d.alert>0){
            warning.Text="已达到 "+(d.alert==1000?"1 GB":d.alert+" MB");
            System.Media.SystemSounds.Exclamation.Play();
        }
        if(logBox.Text!=d.log){
            logBox.Text=d.log;logBox.SelectionStart=logBox.TextLength;logBox.ScrollToCaret();
        }
    }
    bool ConfirmStop(){
        return MessageBox.Show(this,"当前连接将断开，确定结束会话吗？","PortMate",MessageBoxButtons.YesNo,MessageBoxIcon.Question)==DialogResult.Yes;
    }
    void HelpPage(){
        if(!live&&!String.IsNullOrEmpty(previousLog)&&MessageBox.Show(this,"要保存上次会话的诊断日志吗？点「否」继续查看帮助。","PortMate",MessageBoxButtons.YesNo)==DialogResult.Yes){SaveLog(previousLog);return;}
        MessageBox.Show(this,"房主\n在游戏主菜单选择「开始检测」，再切回游戏开房。选中新增的游戏进程，确认端口，复制邀请私发给好友。\n\n玩家\n选择「加入好友」，粘贴邀请。测试通过后在游戏中填写界面显示的 IP 和端口。\n\n连不上？\n客机无需自己的公网 IPv6，能访问房主的 IPv6 即可。房主需要接收入站连接。试试交换房主或切换手机热点。请勿关闭防火墙。\n\n点「网络检测」选择联机网卡。默认自动，手动可选 WLAN 或以太网，不改系统路由。\n\n点顶部「防火墙」调整下次建房偏好。明文模式下游戏和聊天可能被读取，请勿使用敏感密码。流量提醒只在本场生效。\n\n测试通过后再进游戏。支持单端口 TCP 或实验性 UDP，不转发局域网广播。房间最长 4 小时。", "PortMate  ·  使用帮助");
    }
    [STAThread]
    static void Main(string[] args){
        Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
        try{
            using(var engine=new Engine())
            using(var form=new PortMate(engine)){
                if(args.Length==1 && args[0]=="--preview"){
                    form.ShowInTaskbar=false;form.StartPosition=FormStartPosition.Manual;
                    form.Location=new Point(-15000,-15000);form.Show();
                    var fixture=new System.Net.Sockets.TcpListener(System.Net.IPAddress.Loopback,0);
                    for(int i=0;i<7;i++){
                        if(i==1)form.Detect(false);
                        if(i==2)form.Join();
                        if(i==3){
                            form.Detect(false);fixture.Start();form.refresh();
                            int port=((System.Net.IPEndPoint)fixture.LocalEndpoint).Port;
                            var table=form.page.Controls.OfType<Surface>().Single().Controls.OfType<ListView>().Single();
                            var item=table.Items.Cast<ListViewItem>().Single(v=>((GamePort)v.Tag).Port==port&&((GamePort)v.Tag).Proto=="TCP");
                            item.Selected=true;
                            if(form.selected==null||!form.selected.Allowed)throw new Exception("Selection failed");
                        }
                        if(i==4)form.Confirm();
                        if(i==5)form.Session(new Reply{mode="join",reach="房主 TCP 已连通 · 握手失败",info="127.0.0.1:7777",seconds=15,tx=1522,hourly=365280,protocol="TCP",until="23:45",log="19:30:01.036  #1 +0ms  连通测试 · 正在连接房主 IPv6 TCP\r\n19:30:01.037  #1 +1ms  TCP 已连接 · 开始 TLS 握手\r\n19:30:16.037  #1 +15001ms  TLS 握手阶段 · 写入 1522 B / 读到 0 B\r\n19:30:16.037  #1 +15001ms  失败 · TLS 握手或证书验证 · 等待超时",failed=1},true);
                        if(i==6)form.Session(new Reply{mode="host",reach="等待好友验证入站",plain=true,seconds=335,tx=15055,rx=348621,hourly=3900000,upRate=45,downRate=1040,info="PX4-（仅作界面预览，实际邀请由房主生成）",protocol="UDP",until="23:45",entry="[2001:db8::1]:12345",log="19:30:01.036  房主 · IPv6 TCP 12345 监听中 → 本机 UDP 7777 · 等待好友测试"},true);
                        form.Refresh();
                        using(var bmp=new Bitmap(form.Width,form.Height)){
                            form.DrawToBitmap(bmp,new Rectangle(0,0,form.Width,form.Height));
                            bmp.Save("dist/view"+i+".png",System.Drawing.Imaging.ImageFormat.Png);
                        }
                    }
                    fixture.Stop();
                    return;
                }
                Application.Run(form);
            }
        }catch(Exception e){
            if(args.Length>0){File.WriteAllText("dist/preview-error.txt",e.ToString());Environment.ExitCode=1;}
            else MessageBox.Show(e.Message,"PortMate 无法启动");
        }
    }
}
